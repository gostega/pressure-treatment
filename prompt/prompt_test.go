package prompt

import (
	"os"
	"strings"
	"testing"

	"github.com/gostega/pressure-treatment/company"
	"github.com/gostega/pressure-treatment/persona"
	"github.com/gostega/pressure-treatment/stage"
	"github.com/gostega/pressure-treatment/target"
)

// The target-driven template renders the committed run's prompt byte for
// byte: moving blast-radius into a target file changed nothing the adopter
// sees, so the next run against it changes only the commit.
func TestRenderMatchesCommittedRun(t *testing.T) {
	run := "../runs/2026-11-13-toy-gateway-sre-lead-4h-02"
	m, err := stage.ReadManifest(run)
	if err != nil {
		t.Fatal(err)
	}
	p, err := persona.Load("../personas/" + m.Persona + ".yaml")
	if err != nil {
		t.Fatal(err)
	}
	c, err := company.Load("../companies/" + m.Company + "/company.yaml")
	if err != nil {
		t.Fatal(err)
	}
	tg, err := target.Load("../targets/blast-radius/target.yaml")
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile(run + "/prompt.md")
	if err != nil {
		t.Fatal(err)
	}
	got, err := Render("../templates/adopter-prompt.md", p, c, tg, m, m.Workspace)
	if err != nil {
		t.Fatal(err)
	}
	if got != string(want) {
		t.Errorf("prompt differs from the committed run's:\n--- got\n%s\n--- want\n%s", got, want)
	}
}

// A whole-checkout source is named by its extension, not as a directory
// (issue #11).
func TestRenderRootSource(t *testing.T) {
	run := "../runs/2026-11-13-toy-gateway-sre-lead-4h-02"
	m, err := stage.ReadManifest(run)
	if err != nil {
		t.Fatal(err)
	}
	p, _ := persona.Load("../personas/" + m.Persona + ".yaml")
	c, _ := company.Load("../companies/" + m.Company + "/company.yaml")
	tg, err := target.Load("../targets/surfactor-board/target.yaml")
	if err != nil {
		t.Fatal(err)
	}
	got, err := Render("../templates/adopter-prompt.md", p, c, tg, m, m.Workspace)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "**Do not read its `*.go` files**, wherever they are;") || strings.Contains(got, "under `./`") {
		t.Errorf("source line wrong:\n%s", got)
	}
}
