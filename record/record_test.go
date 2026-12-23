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
	stages := map[string]verify.Stage{"setup": {}, "first_run": {}}
	r := Record{
		RunID: "2026-10-09-toy-gateway-sre-lead-4h-01", Persona: "sre-lead-4h",
		Company: Company{ID: "toy-gateway", World: "toy-gateway", Seed: 20261008, Supaverse: "0.1.1", SupaverseCommit: "ebbe29851c9378e62e811028943264aed9ab300e", Artifacts: "stopgap"},
		Target:  &Target{ID: "some-app", Commit: "50736708620cdfb757ef1232e7e833fff0fbe481"},
		Backend: "local", Enforcement: "instruction", Started: time.Now().UTC(), Finished: time.Now().UTC(),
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
	// A bad sha must fail validation, and so must a record naming no target.
	r.Target.Commit = "5073670"
	if _, err := Write(filepath.Join(dir, "bad"), "../templates/run-record.schema.json", r); err == nil {
		t.Error("short sha accepted")
	}
	r.Target = nil
	if _, err := Write(filepath.Join(dir, "none"), "../templates/run-record.schema.json", r); err == nil {
		t.Error("record without a target accepted")
	}
	// A score is the target's own shape but always says whether it passed.
	r.Target = &Target{ID: "some-app", Commit: "50736708620cdfb757ef1232e7e833fff0fbe481"}
	r.Score = json.RawMessage(`{"ratio": 2}`)
	if _, err := Write(filepath.Join(dir, "score"), "../templates/run-record.schema.json", r); err == nil {
		t.Error("score without passed accepted")
	}
}

// Real records still validate: one from before targets existed and one from
// the vm backend.
func TestRecordFixtures(t *testing.T) {
	files, _ := filepath.Glob("../testdata/*/record.json")
	if len(files) != 2 {
		t.Fatalf("fixtures: %v, want 2", files)
	}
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

// A documents company's record carries no supaverse fields, and its leak
// check may say it did not apply, but only with nothing found (ADR 0008).
func TestDocumentsCompanyRecord(t *testing.T) {
	r := Record{
		RunID: "2026-11-29-small-site-docker-selfhoster-01", Persona: "docker-selfhoster",
		Company: Company{ID: "small-site", Artifacts: "documents"},
		Target:  &Target{ID: "some-app", Commit: "50736708620cdfb757ef1232e7e833fff0fbe481"},
		Backend: "local", Enforcement: "instruction", Started: time.Now().UTC(), Finished: time.Now().UTC(),
		ActionBudget: 60, Stopped: "completed", Stages: map[string]verify.Stage{"runs": {}}, FurthestStage: -1,
		Leak: leak.NoBundle(),
	}
	dir := t.TempDir()
	schema := "../templates/run-record.schema.json"
	if _, err := Write(dir, schema, r); err != nil {
		t.Fatal(err)
	}
	r.Leak.Hits = []leak.Hit{{File: "transcript.jsonl", Line: 1, Token: "x", Context: "x"}}
	if _, err := Write(filepath.Join(dir, "hits"), schema, r); err == nil {
		t.Error("not_applicable with hits accepted")
	}
	r.Leak = leak.NoBundle()
	r.Company.World = "toy-gateway"
	if _, err := Write(filepath.Join(dir, "mixed"), schema, r); err == nil {
		t.Error("documents company with a world accepted")
	}
	r.Company = Company{ID: "toy-gateway", Artifacts: "stopgap"}
	if _, err := Write(filepath.Join(dir, "short"), schema, r); err == nil {
		t.Error("stopgap company without its supaverse fields accepted")
	}
}

// Every backend the runner has can be recorded. The vm backend's first run
// failed at record because the schema still listed only the first three.
func TestEveryBackendRecords(t *testing.T) {
	for _, b := range []string{"local", "sprite", "container", "vm", "manual"} {
		r := Record{
			RunID: "2026-11-29-small-site-docker-selfhoster-01", Persona: "docker-selfhoster",
			Company: Company{ID: "small-site", Artifacts: "documents"},
			Target:  &Target{ID: "some-app", Commit: "50736708620cdfb757ef1232e7e833fff0fbe481"},
			Backend: b, Enforcement: "sandbox", Started: time.Now().UTC(), Finished: time.Now().UTC(),
			ActionBudget: 60, Stopped: "completed", Stages: map[string]verify.Stage{"runs": {}}, FurthestStage: -1,
			Leak: leak.NoBundle(),
		}
		if _, err := Write(t.TempDir(), "../templates/run-record.schema.json", r); err != nil {
			t.Errorf("backend %s: %v", b, err)
		}
	}
}
