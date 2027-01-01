package company

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadAll(t *testing.T) {
	files, _ := filepath.Glob("../companies/*/company.yaml")
	if len(files) == 0 {
		t.Fatal("no companies")
	}
	for _, f := range files {
		if _, err := Load(f); err != nil {
			t.Errorf("%s: %v", f, err)
		}
	}
}

func writeCompany(t *testing.T, yaml string, readme bool) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "small-site")
	if err := os.MkdirAll(filepath.Join(dir, "documents"), 0o755); err != nil {
		t.Fatal(err)
	}
	if readme {
		if err := os.WriteFile(filepath.Join(dir, "documents", "README.md"), []byte("# docs\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	p := filepath.Join(dir, "company.yaml")
	if err := os.WriteFile(p, []byte(yaml), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

// A documents company has no world; a bundle field or a missing README
// is refused at load (ADR 0008).
func TestDocumentsCompany(t *testing.T) {
	base := "id: small-site\nname: Small Site\nartifacts: documents\nbrief: a small office\nprovides: [host list]\n"
	c, err := Load(writeCompany(t, base, true))
	if err != nil {
		t.Fatal(err)
	}
	if c.HasBundle() {
		t.Error("documents company reports a bundle")
	}
	if _, err := Load(writeCompany(t, base+"seed: 7\n", true)); err == nil {
		t.Error("documents company with a seed accepted")
	}
	if _, err := Load(writeCompany(t, base, false)); err == nil {
		t.Error("documents company without documents/README.md accepted")
	}
	if _, err := Load(writeCompany(t, "id: small-site\nname: S\nartifacts: stopgap\nbrief: b\nprovides: [x]\n", true)); err == nil {
		t.Error("stopgap company without a world accepted")
	}
}

// A company with a desk: what the client would say and the answers are beside
// the documents, and neither is among them (ADR 0018).
func TestBehindAndKey(t *testing.T) {
	c, err := Load("../targets/bas-by-hand/example/company.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if c.BehindDir() == "" || c.KeyDir() == "" {
		t.Fatal("behind/ and key/ were not found")
	}
	files, err := c.KeyFiles()
	if err != nil || len(files) != 1 {
		t.Fatalf("key files: %v, %v", files, err)
	}
	if got, err := c.KeyShowing(); err != nil || len(got) != 0 {
		t.Fatalf("showing: %v, %v", got, err)
	}
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "documents"), 0o755)
	os.MkdirAll(filepath.Join(dir, "key", "more"), 0o755)
	os.WriteFile(filepath.Join(dir, "documents", "receipt.txt"), []byte("Spacers, paid on the family card\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "key", "more", "e.json"), []byte(`[{"note": "paid on the family card", "kind": "purchase"}]`), 0o644)
	got, err := Company{Dir: dir}.KeyShowing()
	if err != nil || len(got) != 1 || got[0] != "paid on the family card" {
		t.Fatalf("a note of the answers printed on a receipt: %v, %v", got, err)
	}
	if plain := (Company{Dir: t.TempDir()}); plain.BehindDir() != "" || plain.KeyDir() != "" {
		t.Fatal("a company without them says it has them")
	}
}
