package runner

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	sprites "github.com/superfly/sprites-go"
)

// Sprite runs the adopter on a Fly.io Sprite: a fresh Firecracker microVM
// that holds nothing but the staged workspace, with an egress policy set
// from outside the VM. That is enforcement by what is checked out (DESIGN.md)
// done literally: the answer key is not on the machine and the adopter
// cannot lift the network policy from inside (ADR 0006).
//
// Needs SPRITE_TOKEN (a Sprites access token) and CLAUDE_CODE_OAUTH_TOKEN
// (from `claude setup-token`), which is passed to the sprite's claude only.
//
// Status: written against sprites-go v0.2.1 and not yet exercised against a
// real sprite; the first sprite run should expect to adjust paths and the
// preinstalled claude's flags.
type Sprite struct {
	Token  string // SPRITE_TOKEN if empty
	Prefix string // sprite name prefix; default "pt"
	Config *sprites.SpriteConfig
}

func (Sprite) Name() string { return "sprite" }

// egress is the whole of what the adopter may reach: the model, and what pip
// needs for `pip install -e ".[dev]"`. No GitHub: issues are drafted as files
// and filed by the runner (ADR 0003). Everything else is denied.
var egress = []sprites.NetworkPolicyRule{
	{Domain: "api.anthropic.com", Action: "allow"},
	{Domain: "statsig.anthropic.com", Action: "allow"},
	{Domain: "pypi.org", Action: "allow"},
	{Domain: "files.pythonhosted.org", Action: "allow"},
	{Domain: "*", Action: "deny"},
}

const spriteHome = "/home/sprite"

func (s Sprite) Run(ctx context.Context, o Options) (Result, error) {
	token := s.Token
	if token == "" {
		token = os.Getenv("SPRITE_TOKEN")
	}
	if token == "" {
		return Result{}, fmt.Errorf("sprite backend: SPRITE_TOKEN is not set")
	}
	oauth := os.Getenv("CLAUDE_CODE_OAUTH_TOKEN")
	if oauth == "" {
		return Result{}, fmt.Errorf("sprite backend: CLAUDE_CODE_OAUTH_TOKEN is not set (claude setup-token)")
	}
	prefix := s.Prefix
	if prefix == "" {
		prefix = "pt"
	}
	name := fmt.Sprintf("%s-%s", prefix, strings.ToLower(filepath.Base(o.RunDir)))
	client := sprites.New(token)
	defer client.Close()

	sp, err := client.CreateSprite(ctx, name, s.Config)
	if err != nil {
		return Result{}, fmt.Errorf("create sprite %s: %w", name, err)
	}
	res := Result{Backend: s.Name(), Enforcement: "sandbox", Permissions: acceptEdits, Transcript: filepath.Join(o.RunDir, "transcript.jsonl")}
	if !o.Keep {
		defer func() { _ = client.DeleteSprite(context.Background(), name) }()
	}
	if err := sp.Client().UpdateNetworkPolicy(ctx, name, &sprites.NetworkPolicy{Rules: egress}); err != nil {
		return res, fmt.Errorf("network policy: %w", err)
	}

	// Ship the workspace as a tarball through the exec stream. The remote
	// layout mirrors the prompt's paths: the prompt must have been rendered
	// with RemoteWorkspace(o.RunDir) as the workspace path.
	tarball, err := tarDir(o.Workspace)
	if err != nil {
		return res, err
	}
	remoteWS := RemoteWorkspace(o.RunDir)
	if err := run(ctx, sp, nil, "mkdir", "-p", remoteWS); err != nil {
		return res, err
	}
	if err := run(ctx, sp, tarball, "tar", "-x", "-C", remoteWS); err != nil {
		return res, fmt.Errorf("upload workspace: %w", err)
	}
	prompt, err := os.ReadFile(o.PromptPath)
	if err != nil {
		return res, err
	}

	stderr, err := os.Create(filepath.Join(o.RunDir, "stderr.log"))
	if err != nil {
		return res, err
	}
	defer stderr.Close()
	cctx, cancel := context.WithCancel(ctx)
	defer cancel()
	cmd := sp.CommandContext(cctx, "claude", claudeArgs(o, acceptEdits)...)
	cmd.Dir = remoteWS
	cmd.Env = []string{
		"HOME=" + spriteHome,
		"CLAUDE_CODE_OAUTH_TOKEN=" + oauth,
	}
	cmd.Stdin = bytes.NewReader(prompt)
	cmd.Stderr = stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return res, err
	}
	stopped := false
	tw, err := newTranscriptWriter(o.RunDir, o.ActionBudget, func() { stopped = true; cancel() })
	if err != nil {
		return res, err
	}
	res.Started = time.Now().UTC()
	if err := cmd.Start(); err != nil {
		tw.close()
		return res, fmt.Errorf("start claude on sprite: %w", err)
	}
	copyErr := tw.copyFrom(stdout)
	waitErr := cmd.Wait()
	res.Finished = time.Now().UTC()
	tw.close()
	res.ToolCalls = tw.toolCalls
	res.CostUSD = tw.cost
	switch {
	case stopped:
		res.Stopped = "budget"
	case waitErr == nil && tw.final:
		res.Stopped = "completed"
	default:
		res.Stopped = "error"
		res.ExitCode = cmd.ExitCode()
	}
	if copyErr != nil {
		return res, copyErr
	}

	// Bring out/ back; nothing else on the sprite is of interest.
	var outTar bytes.Buffer
	dl := sp.CommandContext(ctx, "tar", "-c", "-C", remoteWS, "out")
	dl.Stdout = &outTar
	if err := dl.Run(); err != nil {
		return res, fmt.Errorf("download out/: %w", err)
	}
	if err := os.RemoveAll(filepath.Join(o.Workspace, "out")); err != nil {
		return res, err
	}
	un := exec.CommandContext(ctx, "tar", "-x", "-C", o.Workspace)
	un.Stdin = &outTar
	if err := un.Run(); err != nil {
		return res, fmt.Errorf("extract out/: %w", err)
	}
	if res.Stopped == "error" {
		return res, fmt.Errorf("claude on sprite exited %d: %s", res.ExitCode, tw.failure)
	}
	return res, writeResult(o.RunDir, res)
}

// RemoteWorkspace is where the workspace lives on the sprite. The prompt for
// a sprite run is rendered against this path, not the local one.
func RemoteWorkspace(runDir string) string {
	return filepath.Join(spriteHome, "runs", filepath.Base(runDir), "workspace")
}

func run(ctx context.Context, sp *sprites.Sprite, stdin []byte, name string, args ...string) error {
	cmd := sp.CommandContext(ctx, name, args...)
	if stdin != nil {
		cmd.Stdin = bytes.NewReader(stdin)
	}
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s %s: %w: %s", name, strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return nil
}

func tarDir(dir string) ([]byte, error) {
	cmd := exec.Command("tar", "-c", "-C", dir, ".")
	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("tar %s: %w", dir, err)
	}
	return buf.Bytes(), nil
}
