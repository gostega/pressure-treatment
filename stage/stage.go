// Package stage builds the adopter's workspace: the target's checkout at a
// pinned commit with the target's redactions applied, the company's
// artifacts, and an empty out/ directory. Enforcement by what is checked
// out, not by instruction (DESIGN.md): nothing under registers/, truth/,
// incidents/, degradations.json or world.yaml is ever copied, and a target
// redacts anything of its own that carries the same answer key
// (blast-radius: its vendored bundle).
package stage

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"text/template"
	"time"

	"github.com/gostega/pressure-treatment/company"
	"github.com/gostega/pressure-treatment/persona"
	"github.com/gostega/pressure-treatment/target"
)

// Redaction is a path removed from the adopter's checkout, with the reason,
// as the target declares it. Redactions are recorded in the manifest and the
// run record because the adopter's view of the product differs from the
// commit by exactly this.
type Redaction = target.Redaction

// Degradation records one way the stager coarsened an artifact, the way
// supaverse's degradations.json records what it did to observed/ (ADR 0002).
type Degradation struct {
	Kind    string         `json:"kind"`
	Note    string         `json:"note"`
	Details map[string]any `json:"details,omitempty"`
}

// Options for Stage.
type Options struct {
	RunID     string
	Persona   persona.Persona
	Company   company.Company
	Target    target.Target
	Repo      string            // path to the target's git checkout
	Commit    string            // commit-ish to stage; resolved to a full sha
	Supaverse string            // path to a supaverse checkout (for the bundle)
	RunDir    string            // created; must not exist or be empty
	Also      map[string]Source // the target's other products, by id

	CompanyDir, PersonaFile string // recorded when outside this repository
}

// Source is where a product is staged from.
type Source struct{ Repo, Commit string }

// AlsoStaged is one of the target's other products as it was staged.
type AlsoStaged struct {
	ID     string `json:"id"`
	Commit string `json:"commit"`
	Repo   string `json:"repo"` // the operator's checkout it was staged from
}

// Manifest is written to <run>/stage.json. It carries no answer-key content.
type Manifest struct {
	RunID                string            `json:"run_id"`
	Persona              string            `json:"persona"`
	Company              string            `json:"company"`
	World                string            `json:"world"`
	Seed                 int64             `json:"seed"`
	SupaverseVersion     string            `json:"supaverse_version"`
	SupaverseCommit      string            `json:"supaverse_commit"`
	Artifacts            company.Artifacts `json:"artifacts"`
	Target               string            `json:"target"`
	TargetCommit         string            `json:"target_commit"`
	TargetRepo           string            `json:"target_repo"` // the operator's checkout it was staged from
	Redactions           []Redaction       `json:"redactions"`
	ArtifactDegradations []Degradation     `json:"artifact_degradations"`
	Access               []string          `json:"access"`      // persona access the company provides
	Unavailable          []string          `json:"unavailable"` // persona access it does not
	Workspace            string            `json:"workspace"`
	StagedAt             time.Time         `json:"staged_at"`
	Files                map[string]string `json:"files"` // workspace-relative path -> sha256

	// BlastRadius is the commit in manifests staged before targets existed
	// (ADR 0007); ReadManifest moves it to Target and TargetCommit.
	BlastRadius string `json:"blast_radius,omitempty"`

	// Release is set for a target staged from a release (ADR 0009).
	Release *Release `json:"release,omitempty"`

	// Also are the other products in the test (ADR 0016).
	Also []AlsoStaged `json:"also,omitempty"`

	// CompanyDir and PersonaFile are set for ones kept outside this
	// repository (ADR 0018); otherwise they are found by their ids.
	CompanyDir  string `json:"company_dir,omitempty"`
	PersonaFile string `json:"persona_file,omitempty"`
}

// issueTemplate is what the adopter writes its drafts from: it names the
// product under test, and the seed and register lines are only for a company
// with a world.
func issueTemplate(product, world string) ([]byte, error) {
	t, err := template.New("fieldtest-issue.md").Option("missingkey=error").ParseFiles(filepath.Join(templatesDir(), "fieldtest-issue.md"))
	if err != nil {
		return nil, err
	}
	var b bytes.Buffer
	err = t.Execute(&b, struct{ Product, World string }{product, world})
	return b.Bytes(), err
}

// Stage builds the workspace and returns its manifest.
func Stage(o Options) (Manifest, error) {
	var m Manifest
	if err := emptyDir(o.RunDir); err != nil {
		return m, err
	}
	ws := filepath.Join(o.RunDir, "workspace")
	if err := companyFits(o.Company, o.Target); err != nil {
		return m, err
	}
	sha, err := resolveCommit(o.Repo, o.Commit)
	if err != nil {
		return m, err
	}
	svSha := ""
	if o.Company.HasBundle() {
		if svSha, err = checkBundlePin(o.Supaverse, o.Company); err != nil {
			return m, err
		}
	}
	// Mkdir fails if it is there, so of two stages at once only one goes on.
	if err := os.Mkdir(ws, 0o755); err != nil {
		return m, fmt.Errorf("%w; a run directory is never reused", err)
	}
	if !o.Target.Baseline { // a baseline has no product to check out
		brDir := filepath.Join(ws, o.Target.Checkout)
		if err := archive(o.Repo, sha, brDir); err != nil {
			return m, err
		}
		for _, r := range o.Target.Redact {
			if err := os.RemoveAll(filepath.Join(brDir, r.Path)); err != nil {
				return m, err
			}
		}
		if err := keepOnly(brDir, o.Target.Keep); err != nil {
			return m, err
		}
	}
	downloads := filepath.Join(ws, "downloads")
	if err := buildProgram(o.Repo, sha, o.Target.Build, downloads); err != nil {
		return m, err
	}
	also, err := stageAlso(o, ws, downloads)
	if err != nil {
		return m, err
	}
	var rel *Release
	if r := o.Target.Release; r != nil {
		// A release is staged by its tag, so the checkout is exactly the
		// tree the release was cut from.
		if !isTag(o.Repo, o.Commit, sha) {
			return m, fmt.Errorf("target %s is staged from a release: --commit must be a tag, not %q", o.Target.ID, o.Commit)
		}
		got, err := stageRelease(*r, o.Commit, filepath.Join(ws, r.Dir))
		if err != nil {
			return m, err
		}
		rel = &got
	}
	access, unavailable := intersectAccess(o.Persona.Access, o.Company.Provides)
	var degradations []Degradation
	switch o.Company.Artifacts {
	case company.Stopgap:
		degradations, err = stopgapArtifacts(o.Company.BundlePath(o.Supaverse), filepath.Join(ws, "company"), o.Company, access)
		if err != nil {
			return m, err
		}
	case company.Documents:
		if err := copyTree(o.Company.DocumentsDir(), filepath.Join(ws, "company")); err != nil {
			return m, err
		}
	default:
		return m, fmt.Errorf("artifacts %q: not implemented (supaverse does not export artifacts/ yet)", o.Company.Artifacts)
	}
	out := filepath.Join(ws, "out")
	if o.Target.Baseline { // nobody to report a problem to
		if err := os.MkdirAll(out, 0o755); err != nil {
			return m, err
		}
	} else {
		if err := os.MkdirAll(filepath.Join(out, "issues"), 0o755); err != nil {
			return m, err
		}
		tmpl, err := issueTemplate(o.Target.Name, o.Company.World)
		if err != nil {
			return m, fmt.Errorf("issue template: %w", err)
		}
		if err := os.WriteFile(filepath.Join(out, "ISSUE_TEMPLATE.md"), tmpl, 0o644); err != nil {
			return m, err
		}
	}
	files, err := hashTree(ws)
	if err != nil {
		return m, err
	}
	if err := assertNoAnswerKey(files); err != nil {
		return m, err
	}
	m = Manifest{
		RunID: o.RunID, Persona: o.Persona.ID, Company: o.Company.ID,
		World: o.Company.World, Seed: o.Company.Seed,
		SupaverseVersion: o.Company.SupaverseVersion, SupaverseCommit: svSha,
		Artifacts: o.Company.Artifacts, Target: o.Target.ID, TargetCommit: sha, TargetRepo: absPath(o.Repo),
		Redactions:           o.Target.Redact,
		ArtifactDegradations: degradations, Access: access, Unavailable: unavailable,
		Workspace: ws, StagedAt: time.Now().UTC(), Files: files, Release: rel, Also: also,
		CompanyDir: o.CompanyDir, PersonaFile: o.PersonaFile,
	}
	b, _ := json.MarshalIndent(m, "", "  ")
	return m, os.WriteFile(filepath.Join(o.RunDir, "stage.json"), append(b, '\n'), 0o644)
}

// ReadManifest loads <run>/stage.json.
func ReadManifest(runDir string) (Manifest, error) {
	var m Manifest
	b, err := os.ReadFile(filepath.Join(runDir, "stage.json"))
	if err != nil {
		return m, err
	}
	if err := json.Unmarshal(b, &m); err != nil {
		return m, err
	}
	if m.Target == "" && m.BlastRadius != "" {
		m.Target, m.TargetCommit, m.BlastRadius = "blast-radius", m.BlastRadius, ""
	}
	if m.Redactions == nil {
		m.Redactions = []Redaction{}
	}
	return m, nil
}

func absPath(p string) string {
	if a, err := filepath.Abs(p); err == nil {
		return a
	}
	return p
}

// templatesDir finds templates/ relative to the module root, walking up from
// the working directory; the binary is normally run from the repo.
func templatesDir() string {
	dir, _ := os.Getwd()
	for i := 0; i < 6; i++ {
		if _, err := os.Stat(filepath.Join(dir, "templates", "fieldtest-issue.md")); err == nil {
			return filepath.Join(dir, "templates")
		}
		dir = filepath.Dir(dir)
	}
	return "templates"
}

// intersectAccess keeps the persona's access in the persona's order.
// companyFits refuses a company built for another product. A company's
// target names the product, so it fits every target of that product: the
// target's id or its checkout (surfactor and surfactor-board both check out
// surfactor, ADR 0010).
func companyFits(c company.Company, tg target.Target) error {
	if c.Target == "" || c.Target == tg.ID || c.Target == tg.Checkout {
		return nil
	}
	return fmt.Errorf("company %s is built for target %s, not %s", c.ID, c.Target, tg.ID)
}

func intersectAccess(access, provides []string) (have, missing []string) {
	has := map[string]bool{}
	for _, p := range provides {
		has[p] = true
	}
	for _, a := range access {
		if has[a] {
			have = append(have, a)
		} else {
			missing = append(missing, a)
		}
	}
	return have, missing
}

func emptyDir(dir string) error {
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return os.MkdirAll(dir, 0o755)
	}
	if err != nil {
		return err
	}
	if len(entries) > 0 {
		return fmt.Errorf("%s is not empty; a run directory is never reused", dir)
	}
	return nil
}

// checkBundlePin makes the company's supaverse pin real: the bundle's own
// world.yaml must carry the pinned version and seed, the pinned commit must
// resolve in the checkout, and the bundle on disk must be byte-identical to
// that commit's. "Change one variable at a time" rests on this. Returns the
// pinned commit's full sha.
func checkBundlePin(supaverse string, c company.Company) (string, error) {
	bundle := c.BundlePath(supaverse)
	version, seed, err := worldProvenance(filepath.Join(bundle, "world.yaml"))
	if err != nil {
		return "", err
	}
	if version != c.SupaverseVersion {
		return "", fmt.Errorf("bundle %s is supaverse %s; company %s pins %s", bundle, version, c.ID, c.SupaverseVersion)
	}
	if seed != fmt.Sprint(c.Seed) {
		return "", fmt.Errorf("bundle %s has seed %s; company %s pins %d", bundle, seed, c.ID, c.Seed)
	}
	sha, err := resolveCommit(supaverse, c.SupaverseCommit)
	if err != nil {
		return "", err
	}
	if filepath.IsAbs(c.Bundle) {
		return sha, fmt.Errorf("company %s: bundle must be a path inside the supaverse checkout, got %s", c.ID, c.Bundle)
	}
	diff := exec.Command("git", "-C", supaverse, "diff", "--quiet", sha, "--", c.Bundle)
	diff.Stderr = os.Stderr
	if err := diff.Run(); err != nil {
		if ee, ok := err.(*exec.ExitError); ok && ee.ExitCode() == 1 {
			return sha, fmt.Errorf("bundle %s on disk differs from supaverse %s (%s); check out the pinned commit or re-pin the company", c.Bundle, c.SupaverseCommit, sha[:12])
		}
		return sha, fmt.Errorf("git diff in %s: %w", supaverse, err)
	}
	return sha, nil
}

// worldProvenance reads the two column-zero scalars this needs from a
// machine-written world.yaml without a YAML parser.
func worldProvenance(path string) (version, seed string, err error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", "", fmt.Errorf("not a bundle: %w", err)
	}
	for _, line := range strings.Split(string(b), "\n") {
		switch {
		case strings.HasPrefix(line, "supaverse_version:"):
			version = strings.TrimSpace(strings.TrimPrefix(line, "supaverse_version:"))
		case strings.HasPrefix(line, "seed:"):
			seed = strings.TrimSpace(strings.TrimPrefix(line, "seed:"))
		}
	}
	if version == "" || seed == "" {
		return "", "", fmt.Errorf("%s: no top-level supaverse_version and seed", path)
	}
	return version, seed, nil
}

func resolveCommit(repo, commitish string) (string, error) {
	out, err := exec.Command("git", "-C", repo, "rev-parse", "--verify", commitish+"^{commit}").Output()
	if err != nil {
		return "", fmt.Errorf("resolve %s in %s: %w", commitish, repo, err)
	}
	return strings.TrimSpace(string(out)), nil
}

func archive(repo, sha, dst string) error {
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return err
	}
	ar := exec.Command("git", "-C", repo, "archive", "--format=tar", sha)
	var tarBuf bytes.Buffer
	ar.Stdout = &tarBuf
	ar.Stderr = os.Stderr
	if err := ar.Run(); err != nil {
		return fmt.Errorf("git archive: %w", err)
	}
	un := exec.Command("tar", "-x", "-C", dst)
	un.Stdin = &tarBuf
	un.Stderr = os.Stderr
	if err := un.Run(); err != nil {
		return fmt.Errorf("untar: %w", err)
	}
	return nil
}

func hashTree(root string) (map[string]string, error) {
	files := map[string]string{}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(b)
		rel, _ := filepath.Rel(root, p)
		files[filepath.ToSlash(rel)] = hex.EncodeToString(sum[:])
		return nil
	})
	return files, err
}

// assertNoAnswerKey is the last line of defence: no staged path may look like
// a bundle's answer key, whatever produced it.
func assertNoAnswerKey(files map[string]string) error {
	var bad []string
	for p := range files {
		base := filepath.Base(p)
		// The product's own examples legitimately carry incidents and a
		// tolerance; the company's artifacts never do (supaverse 0.2.0 writes
		// observed/incidents.json with the truth as `actual`, and the world's
		// tolerance). out/ is empty at stage time, so the adopter's own files
		// of those names, written later, are unaffected.
		inCompany := strings.HasPrefix(p, "company/")
		switch {
		case strings.Contains(p, "/registers/"),
			strings.Contains(p, "/truth/"),
			base == "degradations.json",
			base == "world.yaml",
			strings.HasSuffix(base, ".summary.json"),
			base == "log.jsonl",
			inCompany && strings.Contains(p, "/incidents/"),
			inCompany && (strings.Contains(p, "/key/") || strings.Contains(p, "/behind/")),
			inCompany && base == "incidents.json",
			inCompany && base == "backtest_tolerance.json":
			bad = append(bad, p)
		}
	}
	if len(bad) > 0 {
		sort.Strings(bad)
		return fmt.Errorf("answer-key-shaped paths in the workspace: %s", strings.Join(bad, ", "))
	}
	return nil
}

// copyTree copies a directory of regular files, refusing links, so a
// documents company is staged exactly as committed (ADR 0008).
func copyTree(src, dst string) error {
	return filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		to := filepath.Join(dst, rel)
		switch {
		case d.IsDir():
			return os.MkdirAll(to, 0o755)
		case !d.Type().IsRegular():
			return fmt.Errorf("documents: %s is not a regular file", rel)
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(to, b, 0o644)
	})
}
