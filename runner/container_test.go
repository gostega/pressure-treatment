package runner

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gostega/pressure-treatment/target"
)

// The adopter's container sees only the workspace, has no capabilities, no
// Docker socket and no token on its command line, and waits for the gate.
func TestContainerRunArgs(t *testing.T) {
	c := Container{Spec: target.Container{Build: "adopter", Image: "pt-adopter-x", Network: "labnet", DNS: []string{"10.0.0.11"}, DNSSearch: "lab.test", Gate: "adopter/gate.sh"}, TargetDir: "/t"}
	args := c.runArgs("pt-run", Options{Workspace: "/runs/r/workspace", ActionBudget: 10}, "/runs/r/home", "/runs/r/gate")
	got := strings.Join(args, " ")
	for _, want := range []string{
		"--network labnet", "--cap-drop ALL", "--dns 10.0.0.11", "--dns-search lab.test",
		"-v /runs/r/workspace:/work", "-v /runs/r/gate:/gate:ro", "-e CLAUDE_CODE_OAUTH_TOKEN -e",
		"pt-adopter-x -c", "/gate/ready", "--tools Bash,Read,Write,Edit,Glob,Grep",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("run args lack %q:\n%s", want, got)
		}
	}
	for _, bad := range []string{"docker.sock", "--privileged", "NET_ADMIN", "CLAUDE_CODE_OAUTH_TOKEN="} {
		if strings.Contains(got, bad) {
			t.Errorf("run args contain %q", bad)
		}
	}
	gate := strings.Join(c.GateArgs("container:pt-run"), " ")
	if !strings.Contains(gate, "--network container:pt-run --cap-add NET_ADMIN") || !strings.Contains(gate, "/t/adopter/gate.sh:/pt-gate.sh:ro") {
		t.Errorf("gate args = %s", gate)
	}
}

func TestOAuthTokenFile(t *testing.T) {
	t.Setenv("CLAUDE_CODE_OAUTH_TOKEN", "")
	t.Setenv("ANTHROPIC_API_KEY", "")
	p := filepath.Join(t.TempDir(), "tok")
	t.Setenv("PT_TOKEN_FILE", p)
	if _, err := oauthToken(); err == nil {
		t.Error("no token anywhere accepted")
	}
	os.WriteFile(p, []byte("sk-test\n"), 0o644)
	if _, err := oauthToken(); err == nil {
		t.Error("a world-readable token file accepted")
	}
	os.Chmod(p, 0o600)
	if tok, err := oauthToken(); err != nil || tok != "sk-test" {
		t.Errorf("token = %q, %v", tok, err)
	}
}
