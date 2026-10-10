package runner

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// Local runs `claude -p` on this machine with the workspace as its working
// directory and a scrubbed environment. It cannot stop the adopter reading
// outside the workspace, so its enforcement is "instruction": the transcript
// audit catches escapes after the fact. Use it to develop personas and to
// calibrate; use the sprite backend for runs that count (ADR 0006).
type Local struct {
	Claude string // binary; default "claude"
}

func (Local) Name() string { return "local" }

// passEnv is the only environment the adopter inherits: enough to find the
// binary and authenticate, nothing that ties it to the operator's session.
var passEnv = []string{
	"PATH", "LANG", "LC_ALL", "TERM", "TZ",
	"HTTPS_PROXY", "HTTP_PROXY", "NO_PROXY", "https_proxy", "http_proxy", "no_proxy",
	"SSL_CERT_FILE", "SSL_CERT_DIR", "NODE_EXTRA_CA_CERTS", "REQUESTS_CA_BUNDLE", "CURL_CA_BUNDLE", "PIP_CERT",
	"ANTHROPIC_BASE_URL", "ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN", "CLAUDE_CODE_OAUTH_TOKEN",
	"CLAUDE_CODE_PROVIDER_MANAGED_BY_HOST", "CLAUDE_CODE_PROXY_RESOLVES_HOSTS",
}

func (l Local) Run(ctx context.Context, o Options) (Result, error) {
	bin := l.Claude
	if bin == "" {
		bin = "claude"
	}
	home := filepath.Join(o.RunDir, "home")
	if err := os.MkdirAll(home, 0o755); err != nil {
		return Result{}, err
	}
	// A fresh HOME so no operator CLAUDE.md or settings reach the adopter.
	// The onboarding flag is what a first run would otherwise wait on.
	if err := os.WriteFile(filepath.Join(home, ".claude.json"), []byte(`{"hasCompletedOnboarding":true}`+"\n"), 0o644); err != nil {
		return Result{}, err
	}
	// PT_INHERIT_HOME hands the adopter the operator's ~/.claude (credentials,
	// but also any CLAUDE.md and settings). It is recorded in run.json and
	// the record as "inherited" so such a run is never mistaken for a clean
	// one (ADR 0006).
	homeKind := "fresh"
	if os.Getenv("PT_INHERIT_HOME") != "" {
		home = os.Getenv("HOME")
		homeKind = "inherited"
	}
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

	cmd := exec.CommandContext(ctx, bin, claudeArgs(o)...)
	cmd.Dir = o.Workspace
	cmd.Stdin = prompt
	cmd.Stderr = stderr
	cmd.Env = []string{"HOME=" + home}
	for _, k := range passEnv {
		if v, ok := os.LookupEnv(k); ok {
			cmd.Env = append(cmd.Env, k+"="+v)
		}
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return Result{}, err
	}
	res := Result{Backend: l.Name(), Enforcement: "instruction", Home: homeKind, Transcript: filepath.Join(o.RunDir, "transcript.jsonl")}
	stopped := false
	tw, err := newTranscriptWriter(o.RunDir, o.ActionBudget, func() {
		stopped = true
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
	})
	if err != nil {
		return res, err
	}
	res.Started = time.Now().UTC()
	if err := cmd.Start(); err != nil {
		tw.close()
		return res, fmt.Errorf("start %s: %w", bin, err)
	}
	copyErr := tw.copyFrom(stdout)
	waitErr := cmd.Wait()
	res.Finished = time.Now().UTC()
	tw.close()
	res.ToolCalls = tw.toolCalls
	res.CostUSD = tw.cost
	var exit *exec.ExitError
	switch {
	case stopped:
		res.Stopped = "budget"
	case waitErr == nil && tw.final:
		res.Stopped = "completed"
	case errors.As(waitErr, &exit):
		res.Stopped = "error"
		res.ExitCode = exit.ExitCode()
	case waitErr != nil:
		res.Stopped = "error"
		res.ExitCode = -1
	default:
		res.Stopped = "error" // exited 0 without a result line
	}
	if copyErr != nil {
		return res, copyErr
	}
	if res.Stopped == "error" {
		tail, _ := os.ReadFile(filepath.Join(o.RunDir, "stderr.log"))
		return res, fmt.Errorf("claude exited %d: %s", res.ExitCode, strings.TrimSpace(lastLines(string(tail), 5)))
	}
	return res, writeResult(o.RunDir, res)
}

func lastLines(s string, n int) string {
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}
