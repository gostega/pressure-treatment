// Package score runs blast-radius's harness over the adopter's registers
// against the bundle's truth. The adopter never saw the truth; the runner
// computes the score (DESIGN.md, The run record). The product's harness is
// the single scorer, invoked through score.py with the product on the path.
package score

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/gostega/pressure-treatment/record"
)

//go:embed score.py
var scorePy []byte

// Scores is the adopter's registers under their own tolerance and, when the
// bundle carries one, under the world's.
type Scores struct {
	Adopter *record.Score `json:"adopter"`
	World   *record.Score `json:"world"`
}

// Run scores registersDir (the adopter's) and writes <run>/score.json plus
// the materialised harness directories under <run>/score/.
func Run(runDir, blastRadius, bundle, registersDir string) (*Scores, error) {
	dir := filepath.Join(runDir, "score")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	script := filepath.Join(dir, "score.py")
	if err := os.WriteFile(script, scorePy, 0o644); err != nil {
		return nil, err
	}
	cmd := exec.Command("python3", "-I", script, blastRadius, bundle, registersDir, filepath.Join(dir, "registers"))
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil && len(out) == 0 {
		return nil, fmt.Errorf("score.py: %w: %s", err, strings.TrimSpace(stderr.String()))
	}
	var probe struct {
		Error string `json:"error"`
	}
	if json.Unmarshal(out, &probe) == nil && probe.Error != "" {
		return nil, fmt.Errorf("score: %s", probe.Error)
	}
	var s Scores
	if err := json.Unmarshal(out, &s); err != nil {
		return nil, fmt.Errorf("score.py output: %w: %s", err, string(out))
	}
	if s.Adopter == nil {
		return nil, fmt.Errorf("score.py output has no adopter score: %s", string(out))
	}
	b, _ := json.MarshalIndent(s, "", "  ")
	return &s, os.WriteFile(filepath.Join(runDir, "score.json"), append(b, '\n'), 0o644)
}
