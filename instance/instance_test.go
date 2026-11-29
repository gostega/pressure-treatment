package instance

import (
	"os"
	"os/exec"
	"path/filepath"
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

	rep := Check(tg, ws, Binary(tg, checkout, ""), filepath.Join(t.TempDir(), "scratch"))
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

// No database: every instance stage is unreached, with the reason.
func TestCheckNoDatabase(t *testing.T) {
	tg, checkout := fakeTarget(t)
	rep := Check(tg, t.TempDir(), Binary(tg, checkout, ""), t.TempDir())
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
	rep := Check(tg, ws, Binary(tg, checkout, ""), t.TempDir())
	if rep.Error == "" || time.Since(start) > 15*time.Second {
		t.Errorf("error %q after %s", rep.Error, time.Since(start))
	}
}
