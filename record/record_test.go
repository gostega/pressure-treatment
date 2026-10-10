package record

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/gostega/pressure-treatment/leak"
	"github.com/gostega/pressure-treatment/transcript"
	"github.com/gostega/pressure-treatment/verify"
)

func TestWriteValidates(t *testing.T) {
	stages := map[string]verify.Stage{}
	for _, n := range verify.Names {
		stages[n] = verify.Stage{}
	}
	r := Record{
		RunID: "2026-10-09-toy-gateway-sre-lead-4h-01", Persona: "sre-lead-4h",
		Company:     Company{ID: "toy-gateway", World: "toy-gateway", Seed: 20261008, Supaverse: "0.1.1", SupaverseCommit: "ebbe29851c9378e62e811028943264aed9ab300e", Artifacts: "stopgap"},
		BlastRadius: "50736708620cdfb757ef1232e7e833fff0fbe481",
		Backend:     "local", Enforcement: "instruction", Started: time.Now().UTC(), Finished: time.Now().UTC(),
		ActionBudget: 150, Stopped: "completed", Stages: stages, FurthestStage: -1,
		Audit: transcript.Audit{}, Leak: leak.Report{},
	}
	dir := t.TempDir()
	path, err := Write(dir, "../templates/run-record.schema.json", r)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(path)
	var back map[string]any
	if err := json.Unmarshal(b, &back); err != nil {
		t.Fatal(err)
	}
	if back["invalidated"] != nil || back["score"] != nil {
		t.Errorf("nulls not written: %v", back)
	}
	// A bad sha must fail validation.
	r.BlastRadius = "5073670"
	if _, err := Write(filepath.Join(dir, "bad"), "../templates/run-record.schema.json", r); err == nil {
		t.Error("short sha accepted")
	}
}

// Every committed run record validates.
func TestCommittedRuns(t *testing.T) {
	files, _ := filepath.Glob("../runs/*/record.json")
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if err := Validate("../templates/run-record.schema.json", b); err != nil {
			t.Errorf("%s: %v", f, err)
		}
	}
}
