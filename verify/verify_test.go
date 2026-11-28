package verify

import (
	"os"
	"path/filepath"
	"testing"
	"time"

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
