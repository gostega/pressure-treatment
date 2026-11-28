package stage

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gostega/pressure-treatment/company"
	"github.com/gostega/pressure-treatment/persona"
	"github.com/gostega/pressure-treatment/target"
)

func TestRound2(t *testing.T) {
	for v, want := range map[float64]float64{22645899: 23000000, 6723: 6700, 95: 95, 1250000: 1300000, 0: 0, 7: 7} {
		if got := round2(v); got != want {
			t.Errorf("round2(%v) = %v, want %v", v, got, want)
		}
	}
}

// Stages the toy company against the sibling checkouts when they are present
// (../blast-radius and ../supaverse), and proves nothing answer-key-shaped
// reaches the workspace. Skipped otherwise.
func TestStageToyGateway(t *testing.T) {
	br, sv := "../../blast-radius", "../../supaverse"
	if _, err := os.Stat(filepath.Join(sv, "bundles", "toy-gateway", "world.yaml")); err != nil {
		t.Skip("no sibling supaverse checkout")
	}
	if _, err := os.Stat(filepath.Join(br, ".git")); err != nil {
		t.Skip("no sibling blast-radius checkout")
	}
	p, err := persona.Load("../personas/sre-lead-4h.yaml")
	if err != nil {
		t.Fatal(err)
	}
	c, err := company.Load("../companies/toy-gateway/company.yaml")
	if err != nil {
		t.Fatal(err)
	}
	tg, err := target.Load("../targets/blast-radius/target.yaml")
	if err != nil {
		t.Fatal(err)
	}
	run := filepath.Join(t.TempDir(), "2026-01-01-test-01")
	m, err := Stage(Options{RunID: "2026-01-01-test-01", Persona: p, Company: c, Target: tg, Repo: br, Commit: "HEAD", Supaverse: sv, RunDir: run})
	if err != nil {
		t.Fatal(err)
	}
	for p := range m.Files {
		if strings.Contains(p, "examples/bundles") || strings.Contains(p, "test_bundle") {
			t.Errorf("redaction missed: %s", p)
		}
	}
	for _, want := range []string{"company/README.md", "company/platform-data/services.json", "out/ISSUE_TEMPLATE.md", "blast-radius/README.md"} {
		if _, ok := m.Files[want]; !ok {
			t.Errorf("missing %s", want)
		}
	}
	pirs, _ := filepath.Glob(filepath.Join(run, "workspace", "company", "post-incident-reviews", "*.md"))
	if len(pirs) == 0 {
		t.Error("no post-incident reviews written")
	}
	if len(m.Access) == 0 || len(m.Unavailable) == 0 {
		t.Errorf("access = %v, unavailable = %v", m.Access, m.Unavailable)
	}
}

// Manifests staged before targets existed read as blast-radius.
func TestReadOldManifest(t *testing.T) {
	m, err := ReadManifest("../runs/2026-11-13-toy-gateway-sre-lead-4h-02")
	if err != nil {
		t.Fatal(err)
	}
	if m.Target != "blast-radius" || len(m.TargetCommit) != 40 || m.BlastRadius != "" || len(m.Redactions) != 2 {
		t.Errorf("target=%q commit=%q legacy=%q redactions=%d", m.Target, m.TargetCommit, m.BlastRadius, len(m.Redactions))
	}
}
