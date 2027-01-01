package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gostega/pressure-treatment/target"
)

// The audit reads the transcript's paths as the adopter saw them. The first
// vm run's /work paths were all flagged as escapes, and its source reads
// would have gone unseen, while the audit used the host's workspace path.
func TestAdopterWorkspace(t *testing.T) {
	local := "/host/runs/r1/workspace"
	for backend, want := range map[string]string{
		"local":     local,
		"manual":    local,
		"container": "/work",
		"vm":        "/work",
	} {
		if got := adopterWorkspace(backend, "/host/runs/r1", local); got != want {
			t.Errorf("%s: %s, want %s", backend, got, want)
		}
	}
	if got := adopterWorkspace("sprite", "/host/runs/r1", local); got == local {
		t.Errorf("sprite: got the local workspace")
	}
}

// A company or persona outside companies/ and personas/ is found again by its
// path; one of this repository's own by its id, wherever the checkout is.
func TestOutsideRepo(t *testing.T) {
	for p, outside := range map[string]bool{
		"../../companies/thornquay-instruments": false, "../../personas/it-admin-week.yaml": false,
		"../../targets/bas-by-hand/example": true, "/somewhere/private": true,
	} {
		if got := outsideRepo(p); (got != "") != outside {
			t.Errorf("%s: %q", p, got)
		}
	}
}

func TestBaselineNeedsTheVM(t *testing.T) {
	for _, c := range []struct {
		baseline bool
		backend  string
		ok       bool
	}{{true, "vm", true}, {true, "local", false}, {true, "sprite", false}, {false, "local", true}} {
		if err := baselineBackend(target.Target{ID: "x", Baseline: c.baseline}, c.backend); (err == nil) != c.ok {
			t.Errorf("%+v: %v", c, err)
		}
	}
}

// What runs is what the record names: not an edit made since the stage, and
// not a later commit.
func TestDeskAsStaged(t *testing.T) {
	repo := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", repo, "-c", "user.name=t", "-c", "user.email=t@example.test"}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	write := func(s string) {
		os.MkdirAll(filepath.Join(repo, "targets"), 0o755)
		os.WriteFile(filepath.Join(repo, "targets", "desk"), []byte(s), 0o644)
	}
	git("init", "-q")
	write("one")
	git("add", "-A")
	git("commit", "-qm", "one")
	sha := git("rev-parse", "HEAD")
	if err := deskAsStaged(repo, sha); err != nil {
		t.Errorf("unchanged: %v", err)
	}
	write("two")
	if deskAsStaged(repo, sha) == nil {
		t.Error("an edit went unnoticed")
	}
	git("commit", "-qam", "two")
	if deskAsStaged(repo, sha) == nil {
		t.Error("a later commit went unnoticed")
	}
}
