package target

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadBlastRadius(t *testing.T) {
	tg, err := Load("../targets/blast-radius/target.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if tg.Checkout != "blast-radius" || tg.Source.Dir != "core" || len(tg.Stages) != 9 {
		t.Errorf("checkout=%q source=%+v stages=%d", tg.Checkout, tg.Source, len(tg.Stages))
	}
	if tg.Index("backtest_run") != 8 || tg.Index("nope") != -1 {
		t.Errorf("index wrong")
	}
	args := tg.ScorerArgs("/c", "/b", "/r", "/o")
	if !strings.HasSuffix(args[2], "/targets/blast-radius/score.py") || args[3] != "/c" || args[6] != "/o" {
		t.Errorf("scorer args = %v", args)
	}
}

func TestLoadRejects(t *testing.T) {
	base := `id: x
name: x
source: {dir: src}
stage_table: the table
issues: {repo: o/x, label: fieldtest}
`
	for name, body := range map[string]string{
		"no stages":      base,
		"two kinds":      base + "registers_marker: a.json\nstages:\n  - {name: a, command: [x], files: [a.json]}\n",
		"files, no mark": base + "stages:\n  - {name: a, files: [a.json]}\n",
		"bad implied":    base + "stages:\n  - {name: a, implied_by: [b]}\n",
		"unknown field":  base + "stages:\n  - {name: a, command: [x]}\nextra: 1\n",
		"redact no note": base + "redact: [{path: p, reason: r}]\nstages:\n  - {name: a, command: [x]}\n",
	} {
		dir := filepath.Join(t.TempDir(), "x")
		os.MkdirAll(dir, 0o755)
		p := filepath.Join(dir, "target.yaml")
		os.WriteFile(p, []byte(body), 0o644)
		if _, err := Load(p); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	dir := filepath.Join(t.TempDir(), "x")
	os.MkdirAll(dir, 0o755)
	p := filepath.Join(dir, "target.yaml")
	os.WriteFile(p, []byte(base+"stages:\n  - {name: a, command: [x]}\n"), 0o644)
	tg, err := Load(p)
	if err != nil {
		t.Fatalf("minimal target rejected: %v", err)
	}
	if tg.Checkout != "x" || len(tg.Scorer) != 0 {
		t.Errorf("defaults: %+v", tg)
	}
}

// An instance stage needs an instance block, and the block needs a binary
// inside the checkout, a database file name, a ready path and a check.
func TestInstanceValidation(t *testing.T) {
	tg := Target{ID: "x", Name: "x", Checkout: "x", Source: Source{Dir: "pkg"}, StageTable: "the list",
		Stages: []Stage{{Name: "answers", Instance: true}}, Issues: Issues{Repo: "o/x", Label: "fieldtest"}}
	if err := tg.validate("x"); err == nil {
		t.Error("instance stage without an instance block accepted")
	}
	tg.Instance = &Instance{Binary: "bin/x", Database: "x.db", Ready: "/api/version", Check: []string{"true"}}
	if err := tg.validate("x"); err != nil {
		t.Error(err)
	}
	tg.Instance.Binary = "../x"
	if err := tg.validate("x"); err == nil {
		t.Error("binary outside the checkout accepted")
	}
}
