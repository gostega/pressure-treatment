// Package target loads a target definition: the product under test, as the
// runner needs to know it (ADR 0007). Everything product-specific lives in
// targets/<id>/target.yaml; the stager, the audit, verification, scoring
// and the prompt read it from there.
package target

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"
)

// Target is one directory under targets/.
type Target struct {
	ID   string `yaml:"id"`
	Name string `yaml:"name"` // what the adopter is told the product is called

	// Checkout is the product's directory name in the workspace; defaults
	// to the id.
	Checkout string `yaml:"checkout"`

	// Source is the code the adopter may run but never read.
	Source Source `yaml:"source"`

	Redact        []Redaction `yaml:"redact"`
	RedactionNote string      `yaml:"redaction_note"` // one sentence for the prompt; empty when nothing is redacted

	StageTable      string  `yaml:"stage_table"`      // where the adopter finds the stage names
	RegistersMarker string  `yaml:"registers_marker"` // a file that marks the adopter's working directory under out/
	Stages          []Stage `yaml:"stages"`

	Preregistration *Preregistration `yaml:"preregistration"`

	// Instance is how to start the product on the adopter's own data, for
	// stages whose evidence is a running instance (ADR 0007 amendment 1).
	Instance *Instance `yaml:"instance"`

	// Scorer is the command that scores the adopter's work, with
	// placeholders; empty for a target scored on stages alone.
	Scorer []string `yaml:"scorer"`

	Issues Issues `yaml:"issues"`

	// Dir is the directory the file was loaded from ({target} in Scorer).
	Dir string `yaml:"-"`
}

// Source is a directory of the checkout the adopter must not read, and the
// extension of the files in it that count as source ("" for any file).
type Source struct {
	Dir string `yaml:"dir"`
	Ext string `yaml:"ext"`
}

// Redaction is a path removed from the adopter's checkout, with the reason.
type Redaction struct {
	Path   string `yaml:"path" json:"path"`
	Reason string `yaml:"reason" json:"reason"`
}

// Stage is one row of the target's setup path, with exactly one kind of
// evidence:
//
//	command     a shell command that did not fail and contains every string
//	files       every named file exists under the register directory and
//	            holds non-empty JSON
//	implied_by  reached when any of the named stages is
//	result      a result file the product wrote, optionally checked by
//	            fingerprint against the files beside it
//	instance    the target's checker, run against the product started on
//	            the adopter's own database after the run, says so
type Stage struct {
	Name      string   `yaml:"name"`
	Command   []string `yaml:"command"`
	Files     []string `yaml:"files"`
	ImpliedBy []string `yaml:"implied_by"`
	Result    *Result  `yaml:"result"`
	Instance  bool     `yaml:"instance"`
	Evidence  string   `yaml:"evidence"` // the record's evidence line for implied_by
}

// Result is a JSON file the product writes when its check has run. Passed
// is the boolean field carrying its verdict, if any.
type Result struct {
	File        string       `yaml:"file"`
	Passed      string       `yaml:"passed"`
	Fingerprint *Fingerprint `yaml:"fingerprint"`
}

// Fingerprint is sha256 over, for each file in order: its name, NUL, its
// bytes or "<absent>", NUL. Field is where the result file carries it.
type Fingerprint struct {
	Field string   `yaml:"field"`
	Files []string `yaml:"files"`
}

// Preregistration is a file the adopter must write before the product's
// check first runs and not rewrite after. Run is a regexp matching a
// command that runs the check.
type Preregistration struct {
	File string `yaml:"file"`
	Run  string `yaml:"run"`
}

// Instance starts the product after the run on a copy of the database the
// adopter's own instance wrote, and runs the target's checker against it.
// Its public API is the evidence: what the adopter actually used.
//
// Placeholders: {database} the copied database, {port} a free port, in
// Env; {target} this directory and {url} the instance's base URL, in Check.
type Instance struct {
	Binary   string            `yaml:"binary"`   // the executable, relative to the checkout
	Database string            `yaml:"database"` // the file name the adopter's instance created, found under the workspace
	Env      map[string]string `yaml:"env"`
	Ready    string            `yaml:"ready"` // a GET path that answers 200 once the instance is up
	// Check prints {"stages": {"<name>": {"reached": bool, "evidence": "...", "at": "<RFC 3339>"}}}
	// or {"error": "..."}.
	Check []string `yaml:"check"`
}

// Issues says where the runner files the adopter's drafts.
type Issues struct {
	Repo  string `yaml:"repo"`
	Label string `yaml:"label"`
}

var (
	idRe   = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)
	nameRe = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
	repoRe = regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$`)
)

// Load reads targets/<id>/target.yaml.
func Load(path string) (Target, error) {
	var t Target
	f, err := os.Open(path)
	if err != nil {
		return t, err
	}
	defer f.Close()
	dec := yaml.NewDecoder(f)
	dec.KnownFields(true)
	if err := dec.Decode(&t); err != nil {
		return t, fmt.Errorf("%s: %w", path, err)
	}
	t.Dir = filepath.Dir(path)
	if abs, err := filepath.Abs(t.Dir); err == nil {
		t.Dir = abs
	}
	if t.Checkout == "" {
		t.Checkout = t.ID
	}
	if err := t.validate(filepath.Base(filepath.Dir(path))); err != nil {
		return t, fmt.Errorf("%s: %w", path, err)
	}
	return t, nil
}

// LoadID loads targets/<id>/target.yaml under root.
func LoadID(root, id string) (Target, error) {
	return Load(filepath.Join(root, "targets", id, "target.yaml"))
}

func (t Target) validate(dir string) error {
	if !idRe.MatchString(t.ID) {
		return fmt.Errorf("id %q: lower-case letters, digits and hyphens", t.ID)
	}
	if t.ID != dir {
		return fmt.Errorf("id %q does not match directory %q", t.ID, dir)
	}
	if strings.TrimSpace(t.Name) == "" {
		return fmt.Errorf("missing name")
	}
	if strings.ContainsAny(t.Checkout, `/\`) || t.Checkout == "company" || t.Checkout == "out" {
		return fmt.Errorf("checkout %q: one directory name, not company or out", t.Checkout)
	}
	if t.Source.Dir == "" || filepath.IsAbs(t.Source.Dir) || strings.Contains(t.Source.Dir, "..") {
		return fmt.Errorf("source.dir: a path inside the checkout")
	}
	for _, r := range t.Redact {
		if r.Path == "" || r.Reason == "" || filepath.IsAbs(r.Path) || strings.Contains(r.Path, "..") {
			return fmt.Errorf("redact: each entry needs a path inside the checkout and a reason")
		}
	}
	if len(t.Redact) > 0 && strings.TrimSpace(t.RedactionNote) == "" {
		return fmt.Errorf("redaction_note: say what the adopter's checkout omits")
	}
	if strings.TrimSpace(t.StageTable) == "" {
		return fmt.Errorf("missing stage_table")
	}
	if len(t.Stages) == 0 {
		return fmt.Errorf("no stages")
	}
	seen := map[string]bool{}
	for i, s := range t.Stages {
		if !nameRe.MatchString(s.Name) || seen[s.Name] {
			return fmt.Errorf("stage %d: name %q must be unique snake_case", i, s.Name)
		}
		seen[s.Name] = true
		kinds := 0
		for _, set := range []bool{len(s.Command) > 0, len(s.Files) > 0, len(s.ImpliedBy) > 0, s.Result != nil, s.Instance} {
			if set {
				kinds++
			}
		}
		if kinds != 1 {
			return fmt.Errorf("stage %s: exactly one of command, files, implied_by, result, instance", s.Name)
		}
		if s.Instance && t.Instance == nil {
			return fmt.Errorf("stage %s: instance evidence needs an instance block", s.Name)
		}
		if (len(s.Files) > 0 || s.Result != nil) && t.RegistersMarker == "" {
			return fmt.Errorf("stage %s: files and result evidence need registers_marker", s.Name)
		}
		if s.Result != nil && s.Result.File == "" {
			return fmt.Errorf("stage %s: result.file", s.Name)
		}
		if fp := s.Result; fp != nil && fp.Fingerprint != nil && (fp.Fingerprint.Field == "" || len(fp.Fingerprint.Files) == 0) {
			return fmt.Errorf("stage %s: fingerprint needs field and files", s.Name)
		}
	}
	for _, s := range t.Stages {
		for _, n := range s.ImpliedBy {
			if !seen[n] {
				return fmt.Errorf("stage %s: implied_by names unknown stage %q", s.Name, n)
			}
		}
	}
	if p := t.Preregistration; p != nil {
		if p.File == "" || p.Run == "" {
			return fmt.Errorf("preregistration needs file and run")
		}
		if _, err := regexp.Compile(p.Run); err != nil {
			return fmt.Errorf("preregistration.run: %w", err)
		}
	}
	if in := t.Instance; in != nil {
		if in.Binary == "" || filepath.IsAbs(in.Binary) || strings.Contains(in.Binary, "..") {
			return fmt.Errorf("instance.binary: a path inside the checkout")
		}
		if in.Database == "" || strings.ContainsAny(in.Database, `/\`) {
			return fmt.Errorf("instance.database: a file name")
		}
		if !strings.HasPrefix(in.Ready, "/") || len(in.Check) == 0 {
			return fmt.Errorf("instance needs ready (a path) and check")
		}
	}
	if !repoRe.MatchString(t.Issues.Repo) || t.Issues.Label == "" {
		return fmt.Errorf("issues needs repo (owner/name) and label")
	}
	return nil
}

// Names are the stage names in order.
func (t Target) Names() []string {
	n := make([]string, len(t.Stages))
	for i, s := range t.Stages {
		n[i] = s.Name
	}
	return n
}

// Index returns a stage's position, or -1.
func (t Target) Index(name string) int {
	for i, s := range t.Stages {
		if s.Name == name {
			return i
		}
	}
	return -1
}

// Compute returns the fingerprint of dir.
func (f Fingerprint) Compute(dir string) string {
	h := sha256.New()
	for _, name := range f.Files {
		h.Write([]byte(name))
		h.Write([]byte{0})
		if b, err := os.ReadFile(filepath.Join(dir, name)); err == nil {
			h.Write(b)
		} else {
			h.Write([]byte("<absent>"))
		}
		h.Write([]byte{0})
	}
	return "sha256:" + hex.EncodeToString(h.Sum(nil))
}

// ScorerArgs fills the scorer's placeholders.
func (t Target) ScorerArgs(checkout, bundle, registers, out string) []string {
	r := strings.NewReplacer("{target}", t.Dir, "{checkout}", checkout, "{bundle}", bundle, "{registers}", registers, "{out}", out)
	args := make([]string, len(t.Scorer))
	for i, a := range t.Scorer {
		args[i] = r.Replace(a)
	}
	return args
}
