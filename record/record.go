// Package record assembles and validates the run record: the structured
// result of one run, written by the runner from the transcript and the
// workspace (DESIGN.md). templates/run-record.schema.json is the contract;
// the Go type mirrors it and every write is validated against it.
package record

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/santhosh-tekuri/jsonschema/v6"

	"github.com/gostega/pressure-treatment/leak"
	"github.com/gostega/pressure-treatment/stage"
	"github.com/gostega/pressure-treatment/transcript"
	"github.com/gostega/pressure-treatment/verify"
)

// Company provenance, as the record carries it.
type Company struct {
	ID              string `json:"id"`
	World           string `json:"world,omitempty"` // empty for a documents company (ADR 0008)
	Seed            int64  `json:"seed,omitempty"`
	Supaverse       string `json:"supaverse,omitempty"`
	SupaverseCommit string `json:"supaverse_commit,omitempty"`
	Artifacts       string `json:"artifacts"`
}

// Target is the product under test and the commit run against.
type Target struct {
	ID      string   `json:"id"`
	Commit  string   `json:"commit"`
	Release *Release `json:"release,omitempty"`
	// Also are the other products in the test, by id, at their commits
	// (ADR 0016).
	Also map[string]string `json:"also,omitempty"`
}

// Release is the release a target was staged from (ADR 0009).
type Release struct {
	Repo   string            `json:"repo"`
	Tag    string            `json:"tag"`
	Assets map[string]string `json:"assets"`
}

// Record is one run.
type Record struct {
	RunID                    string                  `json:"run_id"`
	Persona                  string                  `json:"persona"`
	Company                  Company                 `json:"company"`
	Target                   *Target                 `json:"target,omitempty"`
	BlastRadius              string                  `json:"blast_radius,omitempty"` // records before ADR 0007
	Redactions               []stage.Redaction       `json:"redactions"`
	ArtifactDegradations     []stage.Degradation     `json:"artifact_degradations"`
	Backend                  string                  `json:"backend"`
	Enforcement              string                  `json:"enforcement"`
	Home                     string                  `json:"home,omitempty"`
	Model                    string                  `json:"model,omitempty"`
	Started                  time.Time               `json:"started"`
	Finished                 time.Time               `json:"finished"`
	WallMinutes              float64                 `json:"wall_minutes"`
	ToolCalls                int                     `json:"tool_calls"`
	ActionBudget             int                     `json:"action_budget"`
	Stopped                  string                  `json:"stopped"`
	CostUSD                  float64                 `json:"cost_usd"`
	Stages                   map[string]verify.Stage `json:"stages"`
	FurthestStage            int                     `json:"furthest_stage"`
	ClaimedStage             string                  `json:"claimed_stage,omitempty"`
	BacktestPassedForAdopter *bool                   `json:"backtest_passed_for_adopter,omitempty"`
	ToleranceWrittenAt       *time.Time              `json:"tolerance_written_at,omitempty"`
	FirstBacktestAt          *time.Time              `json:"first_backtest_at,omitempty"`
	ToleranceRewritten       bool                    `json:"tolerance_rewritten_after_backtest"`
	Score                    json.RawMessage         `json:"score"`       // the target scorer's adopter object, or null
	ScoreWorld               json.RawMessage         `json:"score_world"` // the same under the world's bar, or null
	ScoreError               string                  `json:"score_error,omitempty"`
	DerivedVsStatedFindings  *int                    `json:"derived_vs_stated_findings"`
	Audit                    transcript.Audit        `json:"audit"`
	Leak                     leak.Report             `json:"leak"`
	IssuesDrafted            []string                `json:"issues_drafted"`
	DraftsGarbled            []string                `json:"drafts_garbled,omitempty"` // to be read against the transcript before filing
	IssuesFiled              []string                `json:"issues_filed"`
	Invalidated              *string                 `json:"invalidated"`
	Notes                    string                  `json:"notes,omitempty"`
}

// Validate checks a record's JSON against the schema.
func Validate(schemaPath string, data []byte) error {
	c := jsonschema.NewCompiler()
	sch, err := c.Compile(schemaPath)
	if err != nil {
		return fmt.Errorf("compile %s: %w", schemaPath, err)
	}
	var v any
	if err := json.Unmarshal(data, &v); err != nil {
		return err
	}
	if err := sch.Validate(v); err != nil {
		return fmt.Errorf("run record: %w", err)
	}
	return nil
}

// Write validates and saves <run>/record.json.
func Write(runDir, schemaPath string, r Record) (string, error) {
	if r.Redactions == nil {
		r.Redactions = []stage.Redaction{}
	}
	if r.ArtifactDegradations == nil {
		r.ArtifactDegradations = []stage.Degradation{}
	}
	if r.IssuesDrafted == nil {
		r.IssuesDrafted = []string{}
	}
	if r.IssuesFiled == nil {
		r.IssuesFiled = []string{}
	}
	if r.Audit.SourceReads == nil {
		r.Audit.SourceReads = []string{}
	}
	if r.Audit.Escapes == nil {
		r.Audit.Escapes = []string{}
	}
	if r.Leak.Hits == nil {
		r.Leak.Hits = []leak.Hit{}
	}
	if r.Leak.Modified == nil {
		r.Leak.Modified = []string{}
	}
	b, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return "", err
	}
	b = append(b, '\n')
	if err := Validate(schemaPath, b); err != nil {
		return "", err
	}
	path := filepath.Join(runDir, "record.json")
	return path, os.WriteFile(path, b, 0o644)
}

// Read loads <run>/record.json.
func Read(runDir string) (Record, error) {
	var r Record
	b, err := os.ReadFile(filepath.Join(runDir, "record.json"))
	if err != nil {
		return r, err
	}
	return r, json.Unmarshal(b, &r)
}
