// Package prompt renders the adopter prompt from a persona, a company and a
// staged workspace. The template is templates/adopter-prompt.md; everything in
// it is substituted from those three, nothing else is added (DESIGN.md: the
// adopter is told what it has, not what we are measuring).
package prompt

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"text/template"

	"github.com/gostega/pressure-treatment/company"
	"github.com/gostega/pressure-treatment/persona"
	"github.com/gostega/pressure-treatment/stage"
)

// Fields is everything the template may reference.
type Fields struct {
	RunID, PersonaID, Role, CompanyName, Situation, Goal, Temperament string
	Tooling, TimeBudget, AccessList, Unavailable                      string
	ActionBudget                                                      int
	BlastRadiusPath, Commit, ArtifactsPath, OutPath, WorkspacePath    string
	World, SupaverseVersion                                           string
	Seed                                                              int64
}

// Render fills the template for a staged run. Paths are the ones the adopter
// will see, which for a sprite differ from the local run directory.
func Render(templatePath string, p persona.Persona, c company.Company, m stage.Manifest, workspace string) (string, error) {
	t, err := template.New(filepath.Base(templatePath)).Option("missingkey=error").ParseFiles(templatePath)
	if err != nil {
		return "", err
	}
	f := Fields{
		RunID: m.RunID, PersonaID: p.ID, Role: p.Role, CompanyName: c.Name,
		Situation: oneLine(p.Situation), Goal: oneLine(p.Goal), Temperament: oneLine(p.Temperament),
		Tooling: p.Tooling, TimeBudget: p.TimeBudget, AccessList: joinAccess(m.Access), Unavailable: unavailable(m.Unavailable),
		ActionBudget:    p.ActionBudget,
		BlastRadiusPath: filepath.Join(workspace, "blast-radius"), Commit: m.BlastRadius,
		ArtifactsPath: filepath.Join(workspace, "company"), OutPath: filepath.Join(workspace, "out"),
		WorkspacePath: workspace, World: c.World, SupaverseVersion: c.SupaverseVersion, Seed: c.Seed,
	}
	var buf bytes.Buffer
	if err := t.Execute(&buf, f); err != nil {
		return "", err
	}
	return buf.String(), nil
}

// Write renders and saves <run>/prompt.md.
func Write(runDir, templatePath string, p persona.Persona, c company.Company, m stage.Manifest, workspace string) (string, error) {
	s, err := Render(templatePath, p, c, m, workspace)
	if err != nil {
		return "", err
	}
	path := filepath.Join(runDir, "prompt.md")
	return path, os.WriteFile(path, []byte(s), 0o644)
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

func unavailable(a []string) string {
	if len(a) == 0 {
		return ""
	}
	items := make([]string, len(a))
	for i, v := range a {
		items[i] = "the " + v
	}
	if len(items) == 1 {
		return " You do not have " + items[0] + " today."
	}
	return " You do not have " + strings.Join(items[:len(items)-1], ", ") + " or " + items[len(items)-1] + " today."
}

func joinAccess(a []string) string {
	switch len(a) {
	case 0:
		return "no documents beyond those"
	case 1:
		return "the " + a[0]
	}
	return "the " + strings.Join(a[:len(a)-1], ", the ") + " and the " + a[len(a)-1]
}
