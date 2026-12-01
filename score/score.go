// Package score runs the target's scorer over the adopter's work against
// the bundle's truth. The adopter never saw the truth; the runner computes
// the score (DESIGN.md, The run record). The scorer is the target's own
// command (ADR 0007); for blast-radius it is targets/blast-radius/score.py,
// which runs the product's harness at the commit under test.
//
// A scorer prints one JSON object, {"adopter": {...}, "world": {...} or
// null}, or {"error": "..."}. Each score object carries at least a boolean
// "passed"; the rest is the target's own shape and is recorded as it is.
package score

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/gostega/pressure-treatment/target"
)

// Scores is the adopter's work under their own declared bar and, when the
// bundle carries one, under the world's.
type Scores struct {
	Adopter json.RawMessage `json:"adopter"`
	World   json.RawMessage `json:"world"`
}

// ErrNoScorer is returned for a target scored on stages alone.
var ErrNoScorer = fmt.Errorf("target has no scorer")

// Run scores registersDir (the adopter's) with checkout as the harness and
// writes <run>/score.json; the scorer's scratch output goes under
// <run>/score/.
func Run(runDir string, tg target.Target, checkout, bundle, registersDir, workspace, repo string) (*Scores, error) {
	if len(tg.Scorer) == 0 {
		return nil, ErrNoScorer
	}
	dir := filepath.Join(runDir, "score")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	args := tg.ScorerArgsWith(checkout, bundle, registersDir, filepath.Join(dir, "registers"), workspace, repo)
	for i := range args {
		args[i] = strings.ReplaceAll(args[i], "{run}", runDir)
	}
	cmd := exec.Command(args[0], args[1:]...)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil && len(out) == 0 {
		return nil, fmt.Errorf("%s: %w: %s", filepath.Base(args[0]), err, strings.TrimSpace(stderr.String()))
	}
	var probe struct {
		Error string `json:"error"`
	}
	if json.Unmarshal(out, &probe) == nil && probe.Error != "" {
		return nil, fmt.Errorf("score: %s", probe.Error)
	}
	var s Scores
	if err := json.Unmarshal(out, &s); err != nil {
		return nil, fmt.Errorf("scorer output: %w: %s", err, string(out))
	}
	if len(s.Adopter) == 0 || string(s.Adopter) == "null" {
		return nil, fmt.Errorf("scorer output has no adopter score: %s", string(out))
	}
	for _, v := range []json.RawMessage{s.Adopter, s.World} {
		if len(v) == 0 || string(v) == "null" {
			continue
		}
		var p struct {
			Passed *bool `json:"passed"`
		}
		if json.Unmarshal(v, &p) != nil || p.Passed == nil {
			return nil, fmt.Errorf("scorer output: a score without a boolean passed: %s", string(v))
		}
	}
	if len(s.World) == 0 {
		s.World = json.RawMessage("null")
	}
	b, _ := json.MarshalIndent(s, "", "  ")
	return &s, os.WriteFile(filepath.Join(runDir, "score.json"), append(b, '\n'), 0o644)
}
