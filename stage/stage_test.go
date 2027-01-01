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
	m, err := ReadManifest("../testdata/blast-radius-run")
	if err != nil {
		t.Fatal(err)
	}
	if m.Target != "blast-radius" || len(m.TargetCommit) != 40 || m.BlastRadius != "" || len(m.Redactions) != 2 {
		t.Errorf("target=%q commit=%q legacy=%q redactions=%d", m.Target, m.TargetCommit, m.BlastRadius, len(m.Redactions))
	}
}

// A documents company stages with no supaverse checkout at all: its
// documents/ becomes company/ verbatim (ADR 0008).
func TestStageDocumentsCompany(t *testing.T) {
	br := "../../blast-radius"
	if _, err := os.Stat(filepath.Join(br, ".git")); err != nil {
		t.Skip("no sibling blast-radius checkout")
	}
	dir := filepath.Join(t.TempDir(), "small-site")
	if err := os.MkdirAll(filepath.Join(dir, "documents", "hosts"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{"documents/README.md": "# Small Site\n", "documents/hosts/list.md": "mail\n",
		"company.yaml": "id: small-site\nname: Small Site\nartifacts: documents\nbrief: a small office\nprovides: [host list]\n"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	c, err := company.Load(filepath.Join(dir, "company.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	p, err := persona.Load("../personas/sre-lead-4h.yaml")
	if err != nil {
		t.Fatal(err)
	}
	tg, err := target.Load("../targets/blast-radius/target.yaml")
	if err != nil {
		t.Fatal(err)
	}
	run := filepath.Join(t.TempDir(), "2026-01-01-docs-01")
	m, err := Stage(Options{RunID: "2026-01-01-docs-01", Persona: p, Company: c, Target: tg, Repo: br, Commit: "HEAD", RunDir: run})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"company/README.md", "company/hosts/list.md", "out/ISSUE_TEMPLATE.md"} {
		if _, ok := m.Files[want]; !ok {
			t.Errorf("missing %s", want)
		}
	}
	if m.SupaverseCommit != "" || m.World != "" {
		t.Errorf("supaverse fields set: %q %q", m.SupaverseCommit, m.World)
	}
}

// A company names a product: it fits every target that checks that product
// out, and no other (ADR 0010).
func TestCompanyFits(t *testing.T) {
	c := company.Company{ID: "clinic", Target: "surfactor"}
	for _, tg := range []target.Target{{ID: "surfactor", Checkout: "surfactor"}, {ID: "surfactor-board", Checkout: "surfactor"}} {
		if err := companyFits(c, tg); err != nil {
			t.Errorf("%s: %v", tg.ID, err)
		}
	}
	if companyFits(c, target.Target{ID: "blast-radius", Checkout: "blast-radius"}) == nil {
		t.Error("a surfactor company fitted blast-radius")
	}
	if companyFits(company.Company{ID: "any"}, target.Target{ID: "blast-radius", Checkout: "blast-radius"}) != nil {
		t.Error("a company with no target refused one")
	}
}

// The adopter's issue template names the product it is testing, not the
// first one this repo tested.
func TestIssueTemplate(t *testing.T) {
	b, err := issueTemplate("jat-util", "")
	if err != nil {
		t.Fatal(err)
	}
	for _, no := range []string{"blast-radius", "supaverse", "register", "{{"} {
		if strings.Contains(string(b), no) {
			t.Errorf("template for a company with no world mentions %q:\n%s", no, b)
		}
	}
	if !strings.Contains(string(b), "company `<company>`, jat-util `<commit>`") {
		t.Errorf("run line:\n%s", b)
	}
	if b, err = issueTemplate("blast-radius", "toy-gateway"); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"setting blast-radius up", "seed `<seed>`", "Never quote register ids"} {
		if !strings.Contains(string(b), want) {
			t.Errorf("template for a world lacks %q:\n%s", want, b)
		}
	}
}

// A baseline has no product: the workspace is the papers and an empty out/,
// and what is behind the company and its answers are in neither (ADR 0018).
func TestStageBaseline(t *testing.T) {
	c, err := company.Load("../targets/bas-by-hand/example/company.yaml")
	if err != nil {
		t.Fatal(err)
	}
	p, err := persona.Load("../targets/bas-by-hand/example-persona.yaml")
	if err != nil {
		t.Fatal(err)
	}
	tg, err := target.Load("../targets/bas-by-hand/target.yaml")
	if err != nil {
		t.Fatal(err)
	}
	stageIt := func(c company.Company) (Manifest, error) {
		return Stage(Options{RunID: "r", Persona: p, Company: c, Target: tg, Repo: "..", Commit: "HEAD",
			RunDir: filepath.Join(t.TempDir(), "r"), CompanyDir: "/elsewhere/example"})
	}
	m, err := stageIt(c)
	if err != nil {
		t.Fatal(err)
	}
	for f := range m.Files {
		if !strings.HasPrefix(f, "company/") {
			t.Errorf("more than the papers: %s", f)
		}
	}
	if len(m.Files) != 3 || m.CompanyDir != "/elsewhere/example" || len(m.TargetCommit) != 40 {
		t.Errorf("%+v", m)
	}
	// Answers put among the papers by mistake stop the stage.
	dir := filepath.Join(t.TempDir(), "example")
	os.MkdirAll(filepath.Join(dir, "documents", "key"), 0o755)
	os.WriteFile(filepath.Join(dir, "documents", "README.md"), []byte("x"), 0o644)
	os.WriteFile(filepath.Join(dir, "documents", "key", "figures.json"), []byte("{}"), 0o644)
	c.Dir = dir
	if _, err := stageIt(c); err == nil || !strings.Contains(err.Error(), "answer-key") {
		t.Errorf("answers among the papers: %v", err)
	}
}
