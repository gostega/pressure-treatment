package leak

import (
	"os"
	"path/filepath"
	"testing"
)

func TestTokens(t *testing.T) {
	got := Tokens(`lost 22,645,899 at 2026-09-07T22:00:00Z; factor 0.65; year 2026; 1,300,000; 94433.50; id e9300b; toolu_2635f; x1418`)
	for _, want := range []string{"22645899", "2026-09-07T22:00:00Z", "2026", "1300000", "94433.5"} {
		if _, ok := got[want]; !ok {
			t.Errorf("missing token %q in %v", want, got)
		}
	}
	for _, no := range []string{"0.65", "65", "0", "9300", "2635", "1418"} {
		if _, ok := got[no]; ok {
			t.Errorf("unexpected token %q", no)
		}
	}
}

// A secret seen only in the answer key is a hit; one also visible in the
// staged inputs is not; an adopter-modified input does not widen the baseline.
func TestCheck(t *testing.T) {
	dir := t.TempDir()
	bundle := filepath.Join(dir, "bundle")
	for p, body := range map[string]string{
		"registers/services.json":    `[{"id":"auth","secret_value":123456}]`,
		"incidents/inc-1.json":       `{"window":{"start":"2026-09-08T03:20:00Z"}}`,
		"truth/inc-1.summary.json":   `{"lost_value":987654}`,
		"observed/degradations.json": `[]`,
		"world.yaml":                 "seed: 20261008\n",
	} {
		must(t, os.MkdirAll(filepath.Dir(filepath.Join(bundle, p)), 0o755))
		must(t, os.WriteFile(filepath.Join(bundle, p), []byte(body), 0o644))
	}
	ws := filepath.Join(dir, "run", "workspace")
	visible := map[string]string{
		"blast-radius/README.md":       "see 2026-09-08T03:20:00Z in the example",
		"company/platform-data/x.json": `{"v": 123456}`,
	}
	staged := map[string]string{}
	for p, body := range visible {
		must(t, os.MkdirAll(filepath.Dir(filepath.Join(ws, p)), 0o755))
		must(t, os.WriteFile(filepath.Join(ws, p), []byte(body), 0o644))
		staged[p] = sha([]byte(body))
	}
	// The adopter edits a visible file to contain a secret: not a baseline.
	must(t, os.WriteFile(filepath.Join(ws, "company/platform-data/x.json"), []byte(`{"v": 123456, "lost": 987654}`), 0o644))
	must(t, os.MkdirAll(filepath.Join(ws, "out"), 0o755))
	must(t, os.WriteFile(filepath.Join(ws, "out", "report.md"), []byte("we lost 987,654 and the seed was 20261008 at 2026-09-08T03:20:00Z"), 0o644))
	prompt := filepath.Join(dir, "run", "prompt.md")
	must(t, os.WriteFile(prompt, []byte("seed `20261008`"), 0o644))

	keyFiles, err := AnswerKey(bundle)
	if err != nil {
		t.Fatal(err)
	}
	r, err := Check(keyFiles, ws, "blast-radius", prompt, "", staged)
	must(t, err)
	if len(r.Modified) != 1 || r.Modified[0] != "company/platform-data/x.json" {
		t.Errorf("modified = %v", r.Modified)
	}
	tokens := map[string]bool{}
	for _, h := range r.Hits {
		tokens[h.Token] = true
	}
	if !tokens["987654"] {
		t.Errorf("truth value not reported: %+v", r.Hits)
	}
	if tokens["20261008"] || tokens["2026-09-08T03:20:00Z"] {
		t.Errorf("visible tokens reported: %+v", r.Hits)
	}
	// 123456 was only visible in the modified file, which is excluded from the baseline, so it stays secret.
	if r.Secrets != 2 { // 987654 and 123456
		t.Errorf("secrets = %d, want 2", r.Secrets)
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// A target's own answer key (no bundle) is checked like a bundle's
// (issue #10): its tokens in the adopter's output are hits.
func TestCheckTargetAnswerKey(t *testing.T) {
	dir := t.TempDir()
	key := filepath.Join(dir, "estate.json")
	must(t, os.WriteFile(key, []byte(`{"seed": 41870, "outage": {"start": "2026-11-02T04:10:00Z"}}`), 0o644))
	ws := filepath.Join(dir, "run", "workspace")
	for _, d := range []string{"out", "surfactor", "company"} {
		must(t, os.MkdirAll(filepath.Join(ws, d), 0o755))
	}
	must(t, os.WriteFile(filepath.Join(ws, "out", "notes.md"), []byte("the outage began 2026-11-02T04:10:00Z"), 0o644))
	prompt := filepath.Join(dir, "run", "prompt.md")
	must(t, os.WriteFile(prompt, []byte("build the board"), 0o644))
	r, err := Check([]string{key}, ws, "surfactor", prompt, "", nil)
	must(t, err)
	found := false
	for _, h := range r.Hits {
		found = found || h.Token == "2026-11-02T04:10:00Z"
		if h.Token == "41870" {
			t.Errorf("a token the adopter never wrote was reported: %+v", h)
		}
	}
	if r.NotApplicable != "" || r.Secrets == 0 || !found {
		t.Errorf("report = %+v", r)
	}
	if _, err := Check(nil, ws, "surfactor", prompt, "", nil); err == nil {
		t.Error("no answer-key files accepted")
	}
}

// A baseline has no checkout (ADR 0018); a product's missing one is an error.
func TestCheckWithoutCheckout(t *testing.T) {
	ws := t.TempDir()
	os.MkdirAll(filepath.Join(ws, "company"), 0o755)
	os.MkdirAll(filepath.Join(ws, "out"), 0o755)
	os.WriteFile(filepath.Join(ws, "out", "notes.md"), []byte("the answer is 98765\n"), 0o644)
	key := filepath.Join(t.TempDir(), "key.json")
	os.WriteFile(key, []byte(`{"answer": 98765}`), 0o644)
	r, err := Check([]string{key}, ws, "", filepath.Join(ws, "prompt.md"), "", nil)
	if err != nil || len(r.Hits) != 1 || len(r.Modified) != 0 {
		t.Fatalf("%+v, %v", r, err)
	}
	if _, err := Check([]string{key}, ws, "product", filepath.Join(ws, "prompt.md"), "", nil); err == nil {
		t.Error("a missing checkout went unnoticed")
	}
}
