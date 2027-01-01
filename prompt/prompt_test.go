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

// The target-driven template renders the fixture run's prompt byte for
// byte: moving blast-radius into a target file changed nothing the adopter
// sees, so a later run against it changes only the commit and what has been
// added to the template since, which is taken out here by name.
func TestRenderMatchesFixtureRun(t *testing.T) {
	run := "../testdata/blast-radius-run"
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
	// The fixture's run was before testers were asked for friction.
	before, rest, ok := strings.Cut(got, "Things that work and would still trouble a person count too.")
	_, after, ok2 := strings.Cut(rest, "\n\n")
	if !ok || !ok2 || !strings.Contains(rest, "/out/friction.md`") {
		t.Fatalf("the prompt does not ask for friction:\n%s", got)
	}
	got = before + after
	if got != string(want) {
		t.Errorf("prompt differs from the fixture's:\n--- got\n%s\n--- want\n%s", got, want)
	}
}

// A whole-checkout source is named by its extension, not as a directory
// (issue #11).
func TestRenderRootSource(t *testing.T) {
	run := "../testdata/blast-radius-run"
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

// Two products given as documentation only (ADR 0016): both are named with
// their own commit and program, and nothing speaks of source that is not
// there.
func TestRenderDocsOnly(t *testing.T) {
	for who, where := range map[string]string{
		"home-keeper-weekend": "pellbrook-house", "it-admin-week": "thornquay-instruments",
		"spiceworks-admin-week": "hollinwick-joinery", "freshdesk-lead-week": "averstoke-lettings",
		"jira-service-manager-week": "brackenmoor-freight", "op-shop-coordinator-week": "marrowbank-opshop",
	} {
		p, err := persona.Load("../personas/" + who + ".yaml")
		if err != nil {
			t.Fatal(err)
		}
		c, err := company.Load("../companies/" + where + "/company.yaml")
		if err != nil {
			t.Fatal(err)
		}
		tg, err := target.Load("../targets/" + c.Target + "/target.yaml")
		if err != nil {
			t.Fatal(err)
		}
		m := stage.Manifest{RunID: "r", TargetCommit: strings.Repeat("a", 40), Access: p.Access,
			Also: []stage.AlsoStaged{{ID: "ubervent", Commit: strings.Repeat("b", 40)}}}
		got, err := Render("../templates/adopter-prompt.md", p, c, tg, m, "/work")
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{
			"the documentation of ITApp at `/work/itapp` (commit `" + m.TargetCommit + "`)",
			"the documentation of Ubervent at `/work/ubervent` (commit `" + m.Also[0].Commit + "`)",
			"`/work/downloads`: `" + tg.Build.As + "`, `" + tg.Also[0].Build.As + "`",
		} {
			if !strings.Contains(got, want) {
				t.Errorf("%s: no %q in:\n%s", who, want, got)
			}
		}
		for _, not := range []string{"Do not read", "a checkout of", "invariant", "estate", "register you will be judged"} {
			if strings.Contains(got, not) {
				t.Errorf("%s: says %q", who, not)
			}
		}
	}
}

// Who does a job by hand is told of no product, no issues and no stages, and
// not what is counted (ADR 0018).
func TestRenderBaseline(t *testing.T) {
	p, err := persona.Load("../targets/bas-by-hand/example-persona.yaml")
	if err != nil {
		t.Fatal(err)
	}
	c, err := company.Load("../targets/bas-by-hand/example/company.yaml")
	if err != nil {
		t.Fatal(err)
	}
	tg, err := target.Load("../targets/bas-by-hand/target.yaml")
	if err != nil {
		t.Fatal(err)
	}
	got, err := Render("../templates/baseline-prompt.md", p, c, tg, stage.Manifest{RunID: "r", TargetCommit: strings.Repeat("a", 40), Access: p.Access}, "/work")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"the papers at `/work/company`", "`/work/out/changes.md`", "the `desk` command are yours as well", "the papers the client sent"} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in:\n%s", want, got)
		}
	}
	for _, not := range []string{"README is where to start", "issues/", "GitHub", "Furthest stage", "/var/lib", "key", "score", "baseline", "Do not read", "aaaa"} {
		if strings.Contains(got, not) {
			t.Errorf("says %q", not)
		}
	}
}
