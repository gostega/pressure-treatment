// Package persona loads a persona file: who the adopter is at the company.
// Personas are parameterised, not prose (DESIGN.md), and strictly typed so a
// misspelt field fails the load instead of silently vanishing from the prompt.
package persona

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

// Persona is one adopter's constraints. Every field reaches the prompt except
// ActionBudget, which the runner enforces (ADR 0004).
type Persona struct {
	ID          string   `yaml:"id"`
	Role        string   `yaml:"role"`
	Situation   string   `yaml:"situation"`
	Access      []string `yaml:"access"`
	Tooling     string   `yaml:"tooling"`
	TimeBudget  string   `yaml:"time_budget"`
	Temperament string   `yaml:"temperament"`
	Goal        string   `yaml:"goal"`

	// ActionBudget is the number of tool calls the runner allows before it
	// stops the adopter. It is how a time budget is enforced on an agent,
	// whose wall clock means nothing (ADR 0004).
	ActionBudget int `yaml:"action_budget"`
}

// Load reads and validates a persona file. The id must match the file's stem
// so a run record's `persona` names a file that exists.
func Load(path string) (Persona, error) {
	var p Persona
	f, err := os.Open(path)
	if err != nil {
		return p, err
	}
	defer f.Close()
	dec := yaml.NewDecoder(f)
	dec.KnownFields(true)
	if err := dec.Decode(&p); err != nil {
		return p, fmt.Errorf("%s: %w", path, err)
	}
	stem := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	if p.ID != stem {
		return p, fmt.Errorf("%s: id %q does not match file name %q", path, p.ID, stem)
	}
	return p, p.validate()
}

func (p Persona) validate() error {
	var missing []string
	for name, v := range map[string]string{
		"role": p.Role, "situation": p.Situation, "tooling": p.Tooling,
		"time_budget": p.TimeBudget, "temperament": p.Temperament, "goal": p.Goal,
	} {
		if strings.TrimSpace(v) == "" {
			missing = append(missing, name)
		}
	}
	if len(p.Access) == 0 {
		missing = append(missing, "access")
	}
	if p.ActionBudget <= 0 {
		missing = append(missing, "action_budget (must be > 0)")
	}
	if len(missing) > 0 {
		return fmt.Errorf("persona %s: missing %s", p.ID, strings.Join(missing, ", "))
	}
	return nil
}
