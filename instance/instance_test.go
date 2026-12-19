package instance

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gostega/pressure-treatment/target"
)

func fakeTarget(t *testing.T) (target.Target, string) {
	t.Helper()
	checkout := t.TempDir()
	build := exec.Command("go", "build", "-o", filepath.Join(checkout, "fakeapp"), "./testdata/fakeapp")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build fake product: %v\n%s", err, out)
	}
	dir, _ := filepath.Abs("testdata")
	return target.Target{
		Dir: dir,
		Stages: []target.Stage{
			{Name: "has_board", Instance: true}, {Name: "has_wal", Instance: true}, {Name: "missing", Instance: true},
		},
		Instance: &target.Instance{
			Binary: "fakeapp", Database: "app.db", Ready: "/api/version",
			Env:   map[string]string{"FAKE_DB": "{database}", "FAKE_PORT": "{port}"},
			Check: []string{"python3", "-I", "{target}/check.py", "{url}"},
		},
	}, checkout
}

// The product starts on a copy of the adopter's database (its -wal
// included), the checker's verdicts come back per stage, the adopter's
// file is untouched, and the instance is gone afterwards.
func TestCheck(t *testing.T) {
	tg, checkout := fakeTarget(t)
	ws := t.TempDir()
	data := filepath.Join(ws, "out", "data")
	os.MkdirAll(data, 0o755)
	db := filepath.Join(data, "app.db")
	os.WriteFile(db, []byte("paths: 2\n"), 0o644)
	os.WriteFile(db+"-wal", []byte("recent\n"), 0o644)
	before, _ := os.Stat(db)

	rep := Check(tg, ws, Binary(tg, checkout, ""), filepath.Join(t.TempDir(), "scratch"), "", "")
	if rep.Error != "" {
		t.Fatal(rep.Error)
	}
	if rep.Database != "out/data/app.db" {
		t.Errorf("database = %q", rep.Database)
	}
	if !rep.Stages["has_board"].Reached || !rep.Stages["has_wal"].Reached {
		t.Errorf("stages = %+v", rep.Stages)
	}
	if m := rep.Stages["missing"]; m.Reached || m.Evidence == "" {
		t.Errorf("unreported stage = %+v", m)
	}
	after, _ := os.Stat(db)
	if !after.ModTime().Equal(before.ModTime()) {
		t.Error("the adopter's database was modified")
	}
	// Nothing should still be listening from the instance's process group:
	// the fake product binds a fresh port, so check none of ours is left.
	if out, _ := exec.Command("pgrep", "-f", "scratch/bin/fakeapp").Output(); len(out) > 0 {
		t.Errorf("instance still running: %s", out)
	}
}

// A database the vm backend found outside the workspace (a Docker volume)
// is read, -wal included, when the workspace has none; one in the
// workspace wins over it.
func TestCheckFound(t *testing.T) {
	tg, checkout := fakeTarget(t)
	ws, found := t.TempDir(), t.TempDir()
	os.MkdirAll(filepath.Join(found, "1"), 0o755)
	db := filepath.Join(found, "1", "app.db")
	os.WriteFile(db, []byte("paths: 2\n"), 0o644)
	os.WriteFile(db+"-wal", []byte("recent\n"), 0o644)
	rep := Check(tg, ws, Binary(tg, checkout, ""), t.TempDir(), "", found)
	if rep.Error != "" || rep.Database != "found:1/app.db" {
		t.Fatalf("database %q, error %q", rep.Database, rep.Error)
	}
	if !rep.Stages["has_board"].Reached || !rep.Stages["has_wal"].Reached {
		t.Errorf("stages = %+v", rep.Stages)
	}
	os.WriteFile(filepath.Join(ws, "app.db"), []byte("paths: 1\n"), 0o644)
	if rep := Check(tg, ws, Binary(tg, checkout, ""), t.TempDir(), "", found); rep.Database != "app.db" {
		t.Errorf("workspace database did not win: %q", rep.Database)
	}
}

// No database: every instance stage is unreached, with the reason.
func TestCheckNoDatabase(t *testing.T) {
	tg, checkout := fakeTarget(t)
	rep := Check(tg, t.TempDir(), Binary(tg, checkout, ""), t.TempDir(), "", "")
	if rep.Error == "" {
		t.Fatal("no error without a database")
	}
}

// A product that never answers is stopped and reported, not waited on forever.
func TestCheckNotReady(t *testing.T) {
	tg, checkout := fakeTarget(t)
	tg.Instance.Ready = "/never"
	ReadyTimeout = 2 * time.Second
	defer func() { ReadyTimeout = 30 * time.Second }()
	ws := t.TempDir()
	os.WriteFile(filepath.Join(ws, "app.db"), []byte("x"), 0o644)
	start := time.Now()
	rep := Check(tg, ws, Binary(tg, checkout, ""), t.TempDir(), "", "")
	if rep.Error == "" || time.Since(start) > 15*time.Second {
		t.Errorf("error %q after %s", rep.Error, time.Since(start))
	}
}

// Sanitize rewrites the copy before the instance starts, never the
// adopter's file; the checker gets {out} and PT_INSTANCE_URL, the URL
// Check chose (ADR 0010).
func TestCheckSanitizeAndOut(t *testing.T) {
	tg, checkout := fakeTarget(t)
	tg.Instance.Sanitize = []string{"sh", "-c", `printf 'sanitised\n' > "$1"`, "sh", "{database}"}
	tg.Instance.Check = []string{"python3", "-I", "{target}/check_out.py", "{url}", "{out}"}
	ws := t.TempDir()
	db := filepath.Join(ws, "app.db")
	os.WriteFile(db, []byte("webhook: http://example.invalid/\n"), 0o644)
	out := t.TempDir()
	rep := Check(tg, ws, Binary(tg, checkout, ""), t.TempDir(), out, "")
	if rep.Error != "" {
		t.Fatal(rep.Error)
	}
	if ev := rep.Stages["has_board"].Evidence; ev != "sanitised" {
		t.Errorf("the instance served %q, not the sanitised copy", ev)
	}
	if b, _ := os.ReadFile(db); string(b) != "webhook: http://example.invalid/\n" {
		t.Errorf("the adopter's database changed: %q", b)
	}
	b, err := os.ReadFile(filepath.Join(out, "seen.json"))
	if err != nil {
		t.Fatalf("the checker wrote nothing to {out}: %v", err)
	}
	var seen map[string]string
	if err := json.Unmarshal(b, &seen); err != nil {
		t.Fatal(err)
	}
	if env := seen["env_url"]; env == "" || env != seen["argv_url"] || !strings.HasPrefix(env, "http://127.0.0.1:") {
		t.Errorf("PT_INSTANCE_URL %q, {url} %q", env, seen["argv_url"])
	}
}

// A sanitize step that fails keeps the instance from starting at all.
func TestCheckSanitizeFails(t *testing.T) {
	tg, checkout := fakeTarget(t)
	tg.Instance.Sanitize = []string{"sh", "-c", "echo refused >&2; exit 3"}
	ws := t.TempDir()
	os.WriteFile(filepath.Join(ws, "app.db"), []byte("paths: 2\n"), 0o644)
	scratch := t.TempDir()
	rep := Check(tg, ws, Binary(tg, checkout, ""), scratch, "", "")
	if !strings.Contains(rep.Error, "sanitize") || !strings.Contains(rep.Error, "refused") {
		t.Fatalf("error = %q", rep.Error)
	}
	if _, err := os.Stat(filepath.Join(scratch, "bin")); err == nil {
		t.Error("the binary was staged to start after a failed sanitize")
	}
}

func TestMain(m *testing.M) {
	RunChildIfAsked()
	os.Exit(m.Run())
}

// A local instance has no interface but loopback (issue #12): a fake
// product that binds every interface is still unreachable from outside
// its namespace, and it cannot reach anything outside either.
func TestCheckIsolated(t *testing.T) {
	tg, checkout := fakeTarget(t)
	tg.Instance.Env["FAKE_BIND_ALL"] = "1"
	tg.Instance.Check = []string{"python3", "-I", "{target}/check_isolated.py", "{url}", "{out}"}
	ws := t.TempDir()
	os.WriteFile(filepath.Join(ws, "app.db"), []byte("paths: 2\n"), 0o644)
	out := t.TempDir()
	rep := Check(tg, ws, Binary(tg, checkout, ""), t.TempDir(), out, "")
	if rep.Error != "" {
		t.Fatal(rep.Error)
	}
	b, err := os.ReadFile(filepath.Join(out, "isolated.json"))
	if err != nil {
		t.Fatal(err)
	}
	var seen struct {
		Interfaces []string `json:"interfaces"`
	}
	json.Unmarshal(b, &seen)
	if len(seen.Interfaces) != 1 || seen.Interfaces[0] != "lo" {
		t.Errorf("the checker's namespace has interfaces %v, want only lo", seen.Interfaces)
	}
}

// A target with no product binary: the checker reads the workspace and what
// the runner collected ({found}) itself, and nothing is started (ADR 0012).
func TestCheckArtefacts(t *testing.T) {
	ws, found := t.TempDir(), t.TempDir()
	os.WriteFile(filepath.Join(found, "marker"), []byte("x"), 0o644)
	script := `import json, os, sys
ws, found = sys.argv[1], sys.argv[2]
print(json.dumps({"stages": {
  "in_found": {"reached": os.path.exists(os.path.join(found, "marker")), "evidence": "marker in found"},
  "in_ws": {"reached": os.path.exists(os.path.join(ws, "x")), "evidence": "x in workspace"}}}))`
	tg := target.Target{
		Dir:      t.TempDir(),
		Stages:   []target.Stage{{Name: "in_found", Instance: true}, {Name: "in_ws", Instance: true}, {Name: "unreported", Instance: true}},
		Instance: &target.Instance{Check: []string{"python3", "-I", "-c", script, "{workspace}", "{found}"}},
	}
	rep := Check(tg, ws, "", t.TempDir(), "", found)
	if rep.Error != "" {
		t.Fatal(rep.Error)
	}
	if !rep.Stages["in_found"].Reached || rep.Stages["in_ws"].Reached || rep.Stages["unreported"].Reached {
		t.Errorf("stages = %+v", rep.Stages)
	}
}
