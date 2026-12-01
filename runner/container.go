package runner

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"github.com/gostega/pressure-treatment/target"
)

// ContainerWorkspace is where the container backend mounts the workspace;
// the prompt's paths are rendered for it.
const ContainerWorkspace = "/work"

// Container runs the adopter in a Docker container on the target's own
// network (ADR 0009): the workspace is the only host directory it sees, it
// runs as the operator's uid with no capabilities, and before claude starts
// the target's gate script runs in the container's network namespace with
// NET_ADMIN, from a second container the adopter cannot reach. The adopter
// has no Docker socket, so it cannot undo the gate or see the estate's
// containers. Enforcement is "sandbox".
type Container struct {
	Spec      target.Container
	TargetDir string // the target's directory: Build and Gate are under it
}

func (Container) Name() string { return "container" }

// GateTimeout bounds waiting for the container to start and the gate to run.
var GateTimeout = 60 * time.Second

func (c Container) Run(ctx context.Context, o Options) (Result, error) {
	token, err := oauthToken()
	if err != nil {
		return Result{}, err
	}
	if err := c.build(o.RunDir); err != nil {
		return Result{}, err
	}
	home := filepath.Join(o.RunDir, "home")
	gate := filepath.Join(o.RunDir, "gate")
	for _, d := range []string{home, gate} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return Result{}, err
		}
	}
	if err := os.WriteFile(filepath.Join(home, ".claude.json"), []byte(`{"hasCompletedOnboarding":true}`+"\n"), 0o644); err != nil {
		return Result{}, err
	}
	os.Remove(filepath.Join(gate, "ready"))
	name := containerName(o.RunDir)
	prompt, err := os.Open(o.PromptPath)
	if err != nil {
		return Result{}, err
	}
	defer prompt.Close()
	stderr, err := os.Create(filepath.Join(o.RunDir, "stderr.log"))
	if err != nil {
		return Result{}, err
	}
	defer stderr.Close()

	cmd := exec.CommandContext(ctx, "docker", c.runArgs(name, o, home, gate)...)
	cmd.Stdin = prompt
	cmd.Stderr = stderr
	// Only the names: docker reads the values from its own environment, so
	// a token never appears in this host's process list.
	cmd.Env = append(os.Environ()[:0:0], "PATH="+os.Getenv("PATH"), "HOME="+os.Getenv("HOME"))
	for _, k := range []string{"ANTHROPIC_API_KEY", "DOCKER_HOST", "DOCKER_CONFIG"} {
		if v, ok := os.LookupEnv(k); ok {
			cmd.Env = append(cmd.Env, k+"="+v)
		}
	}
	if token != "" {
		cmd.Env = append(cmd.Env, "CLAUDE_CODE_OAUTH_TOKEN="+token)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return Result{}, err
	}
	res := Result{Backend: c.Name(), Enforcement: "sandbox", Home: "fresh", Transcript: filepath.Join(o.RunDir, "transcript.jsonl")}
	kill := func() { _ = exec.Command("docker", "kill", name).Run() }
	stopped := false
	tw, err := newTranscriptWriter(o.RunDir, o.ActionBudget, func() { stopped = true; kill() })
	if err != nil {
		return res, err
	}
	res.Started = time.Now().UTC()
	if err := cmd.Start(); err != nil {
		tw.close()
		return res, fmt.Errorf("docker run: %w", err)
	}
	defer kill()
	var gateFailed atomic.Bool
	go func() {
		if err := c.applyGate(name, gate, o.RunDir); err != nil {
			fmt.Fprintf(stderr, "pt: gate failed, stopping the adopter: %v\n", err)
			gateFailed.Store(true)
			kill()
		}
	}()
	copyErr := tw.copyFrom(stdout)
	waitErr := cmd.Wait()
	res.Finished = time.Now().UTC()
	tw.close()
	res.ToolCalls, res.CostUSD = tw.toolCalls, tw.cost
	var exit *exec.ExitError
	switch {
	case gateFailed.Load():
		res.Stopped = "error"
		return res, fmt.Errorf("the network gate did not hold; see %s", filepath.Join(o.RunDir, "gate.log"))
	case stopped:
		res.Stopped = "budget"
	case waitErr == nil && tw.final:
		res.Stopped = "completed"
	case errors.As(waitErr, &exit):
		res.Stopped, res.ExitCode = "error", exit.ExitCode()
	case waitErr != nil:
		res.Stopped, res.ExitCode = "error", -1
	default:
		res.Stopped = "error"
	}
	if copyErr != nil {
		return res, copyErr
	}
	if res.Stopped == "error" {
		tail, _ := os.ReadFile(filepath.Join(o.RunDir, "stderr.log"))
		return res, fmt.Errorf("adopter container exited %d: %s", res.ExitCode, strings.TrimSpace(lastLines(string(tail), 5)))
	}
	return res, writeResult(o.RunDir, res)
}

// TokenFile is where the container backend looks for a long-lived token
// (from `claude setup-token`) when CLAUDE_CODE_OAUTH_TOKEN is not set. It
// must be mode 0600.
func TokenFile() string {
	if p := os.Getenv("PT_TOKEN_FILE"); p != "" {
		return p
	}
	return filepath.Join(os.Getenv("HOME"), ".config", "pressure-treatment", "claude-token")
}

func oauthToken() (string, error) {
	if v := os.Getenv("CLAUDE_CODE_OAUTH_TOKEN"); v != "" {
		return v, nil
	}
	p := TokenFile()
	fi, err := os.Stat(p)
	if err != nil {
		if os.Getenv("ANTHROPIC_API_KEY") != "" {
			return "", nil
		}
		return "", fmt.Errorf("container backend: no token: set CLAUDE_CODE_OAUTH_TOKEN or ANTHROPIC_API_KEY, or put a `claude setup-token` token in %s (mode 600); the operator's ~/.claude is never mounted", p)
	}
	if fi.Mode().Perm()&0o077 != 0 {
		return "", fmt.Errorf("%s is readable by others (%v); chmod 600 it", p, fi.Mode().Perm())
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(b)), nil
}

func containerName(runDir string) string {
	return "pt-" + strings.ToLower(filepath.Base(runDir))
}

// build builds the target's adopter image; its log is <run>/build.log.
func (c Container) build(runDir string) error {
	log, err := os.Create(filepath.Join(runDir, "build.log"))
	if err != nil {
		return err
	}
	defer log.Close()
	b := exec.Command("docker", "build", "-t", c.Spec.Image, filepath.Join(c.TargetDir, c.Spec.Build))
	b.Stdout, b.Stderr = log, log
	if err := b.Run(); err != nil {
		return fmt.Errorf("docker build %s: %w (see %s)", c.Spec.Image, err, log.Name())
	}
	return nil
}

// runArgs is the adopter's docker run. claude waits for /gate/ready, which
// only the operator can write.
func (c Container) runArgs(name string, o Options, home, gate string) []string {
	args := []string{"run", "-i", "--rm", "--name", name,
		"--network", c.Spec.Network,
		"--user", fmt.Sprintf("%d:%d", os.Getuid(), os.Getgid()),
		"--cap-drop", "ALL", "--security-opt", "no-new-privileges",
		"--sysctl", "net.ipv6.conf.all.disable_ipv6=1",
		"-v", o.Workspace + ":" + ContainerWorkspace,
		"-v", home + ":/home/adopter",
		"-v", gate + ":/gate:ro",
		"-e", "HOME=/home/adopter",
		"-e", "CLAUDE_CODE_OAUTH_TOKEN", "-e", "ANTHROPIC_API_KEY",
		"-w", ContainerWorkspace,
	}
	for _, d := range c.Spec.DNS {
		args = append(args, "--dns", d)
	}
	if c.Spec.DNSSearch != "" {
		args = append(args, "--dns-search", c.Spec.DNSSearch)
	}
	args = append(args, "--entrypoint", "sh", c.Spec.Image, "-c",
		`n=0; while [ ! -e /gate/ready ]; do n=$((n+1)); [ $n -gt 600 ] && exit 97; sleep 0.1; done; exec claude "$@"`, "adopter")
	return append(args, claudeArgs(o)...)
}

// applyGate waits for the container, runs the gate script in its network
// namespace, and only then releases claude. Its output is <run>/gate.log.
func (c Container) applyGate(name, gate, runDir string) error {
	log, err := os.Create(filepath.Join(runDir, "gate.log"))
	if err != nil {
		return err
	}
	defer log.Close()
	deadline := time.Now().Add(GateTimeout)
	for {
		out, _ := exec.Command("docker", "inspect", "-f", "{{.State.Running}}", name).Output()
		if strings.TrimSpace(string(out)) == "true" {
			break
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("container %s did not start", name)
		}
		time.Sleep(200 * time.Millisecond)
	}
	g := exec.Command("docker", c.GateArgs("container:"+name)...)
	g.Stdout, g.Stderr = log, log
	if err := g.Run(); err != nil {
		return fmt.Errorf("gate script: %w", err)
	}
	return os.WriteFile(filepath.Join(gate, "ready"), []byte(time.Now().UTC().Format(time.RFC3339)+"\n"), 0o644)
}

// GateArgs runs the gate script with NET_ADMIN in the given network
// namespace ("container:<name>"). The scorer uses the same gate.
func (c Container) GateArgs(netns string) []string {
	return []string{"run", "--rm", "--network", netns, "--cap-add", "NET_ADMIN", "--user", "0",
		"-v", filepath.Join(c.TargetDir, c.Spec.Gate) + ":/pt-gate.sh:ro",
		"--entrypoint", "sh", c.Spec.Image, "/pt-gate.sh"}
}
