// Package prompt renders the adopter prompt from a persona, a company, the
// target and a staged workspace. The template is templates/adopter-prompt.md; everything in
// it is substituted from those, nothing else is added (DESIGN.md: the
// adopter is told what it has, not what we are measuring).
package prompt

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"text/template"

	"github.com/gostega/pressure-treatment/company"
	"github.com/gostega/pressure-treatment/persona"
	"github.com/gostega/pressure-treatment/stage"
	"github.com/gostega/pressure-treatment/target"
)

// Fields is everything the template may reference.
type Fields struct {
	RunID, PersonaID, Role, CompanyName, Situation, Goal, Temperament     string
	Tooling, TimeBudget, AccessList, Unavailable                          string
	ActionBudget                                                          int
	Product, ProductPath, SourceDir, SourceExt, RedactionNote, StageTable string
	Commit, ArtifactsPath, OutPath, WorkspacePath                         string
	CompanyID, World, SupaverseVersion                                    string
	Network, Work, Stop, Downloads, Outside                               string
	Also                                                                  []Also
	Built                                                                 string
	Seed                                                                  int64
	DocsOnly                                                              bool
}

// Also is another product in the test, as the adopter is told of it.
type Also struct{ Name, Path, Commit string }

// Render fills the template for a staged run. Paths are the ones the adopter
// will see, which for a sprite differ from the local run directory.
func Render(templatePath string, p persona.Persona, c company.Company, tg target.Target, m stage.Manifest, workspace string) (string, error) {
	t, err := template.New(filepath.Base(templatePath)).Option("missingkey=error").ParseFiles(templatePath)
	if err != nil {
		return "", err
	}
	f := Fields{
		RunID: m.RunID, PersonaID: p.ID, Role: p.Role, CompanyName: c.Name,
		Situation: oneLine(p.Situation), Goal: oneLine(p.Goal), Temperament: oneLine(p.Temperament),
		Tooling: p.Tooling, TimeBudget: p.TimeBudget, AccessList: joinAccess(m.Access), Unavailable: unavailable(m.Unavailable),
		ActionBudget: p.ActionBudget,
		Product:      tg.Name, ProductPath: filepath.Join(workspace, tg.Checkout), SourceDir: filepath.ToSlash(filepath.Clean(tg.Source.Dir)), SourceExt: tg.Source.Ext,
		RedactionNote: oneLine(tg.RedactionNote), StageTable: tg.StageTable, Commit: m.TargetCommit,
		ArtifactsPath: filepath.Join(workspace, "company"), OutPath: filepath.Join(workspace, "out"),
		WorkspacePath: workspace, CompanyID: c.ID, World: c.World, SupaverseVersion: c.SupaverseVersion, Seed: c.Seed,
	}
	out := strings.NewReplacer("{out}", f.OutPath)
	f.Outside = oneLine(tg.Prompt.Outside)
	f.Network, f.Work, f.Stop = out.Replace(oneLine(tg.Prompt.Network)), out.Replace(oneLine(tg.Prompt.Work)), out.Replace(oneLine(tg.Prompt.Stop))
	if r := tg.Release; r != nil && m.Release != nil {
		names := r.AssetNames(m.Release.Tag)
		quoted := make([]string, len(names))
		for i, n := range names {
			quoted[i] = "`" + n + "`"
		}
		f.Downloads = fmt.Sprintf("the %s release downloads for %s at `%s`: %s.", tg.Name, m.Release.Tag, filepath.Join(workspace, r.Dir), strings.Join(quoted, ", "))
		if r.Note != "" {
			f.Downloads += " " + oneLine(r.Note)
		}
	}
	var built []string
	if tg.Build != nil {
		built = append(built, "`"+tg.Build.As+"`")
	}
	for _, a := range m.Also {
		for _, p := range tg.Also {
			if p.ID != a.ID {
				continue
			}
			f.Also = append(f.Also, Also{Name: p.Name, Path: filepath.Join(workspace, p.ID), Commit: a.Commit})
			if p.Build != nil {
				built = append(built, "`"+p.Build.As+"`")
			}
		}
	}
	if len(built) > 0 {
		f.Built = fmt.Sprintf("the programs, ready to run, at `%s`: %s.", filepath.Join(workspace, "downloads"), strings.Join(built, ", "))
	}
	f.DocsOnly = len(tg.Keep) > 0
	var buf bytes.Buffer
	if err := t.Execute(&buf, f); err != nil {
		return "", err
	}
	return buf.String(), nil
}

// Write renders and saves <run>/prompt.md.
func Write(runDir, templatePath string, p persona.Persona, c company.Company, tg target.Target, m stage.Manifest, workspace string) (string, error) {
	s, err := Render(templatePath, p, c, tg, m, workspace)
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
