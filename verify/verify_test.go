package verify

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/gostega/pressure-treatment/instance"
	"github.com/gostega/pressure-treatment/target"
	"github.com/gostega/pressure-treatment/transcript"
)

func TestVerify(t *testing.T) {
	ws := t.TempDir()
	regs := filepath.Join(ws, "out", "registers")
	if err := os.MkdirAll(regs, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"services.json", "service_dependencies.json", "critical_processes.json", "stated_service_tiers.json", "exposure_unit_usage.json"} {
		if err := os.WriteFile(filepath.Join(regs, n), []byte(`[{"id":"x"}]`), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	os.WriteFile(filepath.Join(regs, "exposure_unit_volume.json"), []byte(`[]`), 0o644) // empty: not reached
	os.MkdirAll(filepath.Join(ws, "out", "issues"), 0o755)
	os.WriteFile(filepath.Join(ws, "out", "issues", "01-x.md"), []byte("x"), 0o644)
	os.WriteFile(filepath.Join(ws, "out", "report.md"), []byte("done\n\nFurthest stage reached: 4 usage\n"), 0o644)
	started := time.Now().Add(-10 * time.Minute)
	tr := &transcript.Transcript{ToolUses: []transcript.ToolUse{
		{Name: "Bash", Input: map[string]any{"command": "python3 -m core.derive_cli examples/acme-payments"}, T: started.Add(2 * time.Minute)},
	}}
	r := Verify(blastRadius(t), ws, tr, started)
	if r.Furthest != 4 {
		t.Errorf("furthest = %d, want 4: %+v", r.Furthest, r.Stages)
	}
	for _, n := range []string{"clone_and_run_example", "vocabulary_declared", "severity_imported", "services_and_edges", "usage_mapped"} {
		if !r.Stages[n].Reached {
			t.Errorf("%s not reached", n)
		}
	}
	for _, n := range []string{"volume_wired", "incidents_found", "tolerance_declared", "backtest_run"} {
		if r.Stages[n].Reached {
			t.Errorf("%s reached", n)
		}
	}
	if m := r.Stages["clone_and_run_example"].Minutes; m == nil || *m < 1.9 || *m > 2.1 {
		t.Errorf("stage 0 minutes = %v", m)
	}
	if r.Claimed != "4 usage" || !r.Report || len(r.IssuesDrafted) != 1 || r.RegistersDir != "out/registers" {
		t.Errorf("claimed=%q report=%v issues=%v regs=%q", r.Claimed, r.Report, r.IssuesDrafted, r.RegistersDir)
	}
}

// Instance stages come from the instance check's report: reached with its
// evidence, unreached with its reason, or all unreached with its error.
func TestInstanceStages(t *testing.T) {
	tg := target.Target{
		Stages:   []target.Stage{{Name: "answers", Instance: true}, {Name: "has_path", Instance: true}},
		Instance: &target.Instance{},
	}
	t0 := time.Date(2026, 11, 29, 10, 0, 0, 0, time.UTC)
	at := t0.Add(12 * time.Minute)
	ws := t.TempDir()
	r := VerifyWith(tg, ws, nil, t0, &instance.Report{Database: "out/data/s.db", Stages: map[string]instance.Stage{
		"answers": {Reached: true, Evidence: "GET /api/version 200", At: &at}, "has_path": {Evidence: "no path with three nodes"},
	}})
	if s := r.Stages["answers"]; !s.Reached || s.Minutes == nil || *s.Minutes != 12 || r.Furthest != 0 {
		t.Errorf("answers = %+v, furthest %d", s, r.Furthest)
	}
	if s := r.Stages["has_path"]; s.Reached || s.Evidence != "no path with three nodes" {
		t.Errorf("has_path = %+v", s)
	}
	r = VerifyWith(tg, ws, nil, t0, &instance.Report{Error: "no s.db anywhere in the workspace"})
	if s := r.Stages["answers"]; s.Reached || s.Evidence != "instance check: no s.db anywhere in the workspace" {
		t.Errorf("error case = %+v", s)
	}
}

func TestKind(t *testing.T) {
	for line, want := range map[string]bool{
		"**Kind:** bug": true, "x\n\n**Kind:** feature request\n": true, "**Kind:** Bug.": true,
		"**Kind:** README MOVING": false, "**Kind:** bug | feature request": true, "no heading, a bug": false,
	} {
		if got := kindRe.MatchString(line); got != want {
			t.Errorf("%q: %v, want %v", line, got, want)
		}
	}
}
