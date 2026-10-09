// Package stage builds the adopter's workspace: a blast-radius checkout at a
// pinned commit with the answer key stripped, the company's artifacts, and an
// empty out/ directory. Enforcement by what is checked out, not by
// instruction (DESIGN.md): nothing under registers/, truth/, incidents/,
// degradations.json or world.yaml is ever copied, and blast-radius's own
// vendored bundle is redacted because it carries the same answer key.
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
	"time"

	"github.com/gostega/pressure-treatment/company"
	"github.com/gostega/pressure-treatment/persona"
)

// Redactions are paths removed from the adopter's blast-radius checkout, with
// the reason. They are recorded in the manifest and the run record because
// the adopter's view of the product differs from the commit by exactly this.
var Redactions = []Redaction{
	{Path: "examples/bundles", Reason: "vendored supaverse bundle: carries registers/ and truth/ for the company's world"},
	{Path: "tests/test_bundle.py", Reason: "asserts against the redacted bundle; would fail for a reason that is not the product's"},
}

type Redaction struct {
	Path   string `json:"path"`
	Reason string `json:"reason"`
}

// Options for Stage.
type Options struct {
	RunID       string
	Persona     persona.Persona
	Company     company.Company
	BlastRadius string // path to a blast-radius git checkout
	Commit      string // commit-ish to stage; resolved to a full sha
	Supaverse   string // path to a supaverse checkout (for the bundle)
	RunDir      string // created; must not exist or be empty
}

// Manifest is written to <run>/stage.json. It carries no answer-key content.
type Manifest struct {
	RunID            string            `json:"run_id"`
	Persona          string            `json:"persona"`
	Company          string            `json:"company"`
	World            string            `json:"world"`
	Seed             int64             `json:"seed"`
	SupaverseVersion string            `json:"supaverse_version"`
	SupaverseCommit  string            `json:"supaverse_commit"`
	Artifacts        company.Artifacts `json:"artifacts"`
	BlastRadius      string            `json:"blast_radius"`
	Redactions       []Redaction       `json:"redactions"`
	Access           []string          `json:"access"`      // persona access the company provides
	Unavailable      []string          `json:"unavailable"` // persona access it does not
	Workspace        string            `json:"workspace"`
	StagedAt         time.Time         `json:"staged_at"`
	Files            map[string]string `json:"files"` // workspace-relative path -> sha256
}

// Stage builds the workspace and returns its manifest.
func Stage(o Options) (Manifest, error) {
	var m Manifest
	if err := emptyDir(o.RunDir); err != nil {
		return m, err
	}
	ws := filepath.Join(o.RunDir, "workspace")
	sha, err := resolveCommit(o.BlastRadius, o.Commit)
	if err != nil {
		return m, err
	}
	brDir := filepath.Join(ws, "blast-radius")
	if err := archive(o.BlastRadius, sha, brDir); err != nil {
		return m, err
	}
	for _, r := range Redactions {
		if err := os.RemoveAll(filepath.Join(brDir, r.Path)); err != nil {
			return m, err
		}
	}
	bundle := o.Company.BundlePath(o.Supaverse)
	access, unavailable := intersectAccess(o.Persona.Access, o.Company.Provides)
	switch o.Company.Artifacts {
	case company.Stopgap:
		if err := stopgapArtifacts(bundle, filepath.Join(ws, "company"), o.Company, access); err != nil {
			return m, err
		}
	default:
		return m, fmt.Errorf("artifacts %q: not implemented (supaverse does not export artifacts/ yet)", o.Company.Artifacts)
	}
	out := filepath.Join(ws, "out")
	if err := os.MkdirAll(filepath.Join(out, "issues"), 0o755); err != nil {
		return m, err
	}
	tmpl, err := os.ReadFile(filepath.Join(templatesDir(), "fieldtest-issue.md"))
	if err != nil {
		return m, fmt.Errorf("issue template: %w", err)
	}
	if err := os.WriteFile(filepath.Join(out, "ISSUE_TEMPLATE.md"), tmpl, 0o644); err != nil {
		return m, err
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
		SupaverseVersion: o.Company.SupaverseVersion, SupaverseCommit: o.Company.SupaverseCommit,
		Artifacts: o.Company.Artifacts, BlastRadius: sha, Redactions: Redactions,
		Access: access, Unavailable: unavailable,
		Workspace: ws, StagedAt: time.Now().UTC(), Files: files,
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
	return m, json.Unmarshal(b, &m)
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
		switch {
		case strings.Contains(p, "/registers/"),
			strings.Contains(p, "/truth/"),
			base == "degradations.json",
			base == "world.yaml",
			strings.HasSuffix(base, ".summary.json"),
			base == "log.jsonl":
			bad = append(bad, p)
		}
	}
	if len(bad) > 0 {
		sort.Strings(bad)
		return fmt.Errorf("answer-key-shaped paths in the workspace: %s", strings.Join(bad, ", "))
	}
	return nil
}
