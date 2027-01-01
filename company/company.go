// Package company loads a company definition: which supaverse world, at which
// seed and version, and where its artifacts come from.
package company

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

// Artifacts says where the adopter's documents come from.
//
//	stopgap   the bundle's observed/ registers handed over as "the data the
//	          platform team already has", plus post-incident reviews the
//	          stager writes from observed/incidents/ and rounded truth
//	          (ADR 0002). Weak: discovery is skipped.
//	exported  supaverse's artifacts/ (does not exist yet).
//	documents the company directory's documents/, copied verbatim; no
//	          supaverse world and no bundle (ADR 0008).
type Artifacts string

const (
	Stopgap   Artifacts = "stopgap"
	Exported  Artifacts = "exported"
	Documents Artifacts = "documents"
)

// Company is one directory under companies/.
type Company struct {
	ID               string    `yaml:"id"`
	Name             string    `yaml:"name"`
	World            string    `yaml:"world"`
	Seed             int64     `yaml:"seed"`
	SupaverseVersion string    `yaml:"supaverse_version"`
	SupaverseCommit  string    `yaml:"supaverse_commit"`
	Bundle           string    `yaml:"bundle"`
	Artifacts        Artifacts `yaml:"artifacts"`
	Brief            string    `yaml:"brief"`
	ExposureUnitWord string    `yaml:"exposure_unit_word"`

	// Target is the product this company's artifacts are built for, when
	// they are built for one (the stopgap hands over blast-radius's register
	// files). The stager refuses a target of any other product (its id or its
	// checkout must match). Empty: any target.
	Target string `yaml:"target"`

	// Provides names the artifact classes the company actually has, in the
	// persona's access vocabulary. A persona's access is intersected with it
	// so the prompt never promises a document that is not there.
	Provides []string `yaml:"provides"`

	// Dir is the directory the file was loaded from, for anything the stager
	// copies beside the generated artifacts (not used by the stopgap).
	Dir string `yaml:"-"`
}

// Load reads companies/<id>/company.yaml.
func Load(path string) (Company, error) {
	var c Company
	f, err := os.Open(path)
	if err != nil {
		return c, err
	}
	defer f.Close()
	dec := yaml.NewDecoder(f)
	dec.KnownFields(true)
	if err := dec.Decode(&c); err != nil {
		return c, fmt.Errorf("%s: %w", path, err)
	}
	c.Dir = filepath.Dir(path)
	dir := filepath.Base(c.Dir)
	if c.ID != dir {
		return c, fmt.Errorf("%s: id %q does not match directory %q", path, c.ID, dir)
	}
	switch c.Artifacts {
	case Stopgap, Exported:
		for name, v := range map[string]string{
			"world": c.World, "supaverse_version": c.SupaverseVersion,
			"supaverse_commit": c.SupaverseCommit, "bundle": c.Bundle,
			"exposure_unit_word": c.ExposureUnitWord,
		} {
			if strings.TrimSpace(v) == "" {
				return c, fmt.Errorf("%s: missing %s", path, name)
			}
		}
		if c.Seed == 0 {
			return c, fmt.Errorf("%s: missing seed", path)
		}
	case Documents:
		// No world: a bundle field here is a half-converted company.
		if c.World != "" || c.Seed != 0 || c.SupaverseVersion != "" || c.SupaverseCommit != "" || c.Bundle != "" || c.ExposureUnitWord != "" {
			return c, fmt.Errorf("%s: a documents company declares no world, seed, supaverse_version, supaverse_commit, bundle or exposure_unit_word", path)
		}
		if _, err := os.Stat(filepath.Join(c.DocumentsDir(), "README.md")); err != nil {
			return c, fmt.Errorf("%s: documents/README.md: %w", path, err)
		}
	default:
		return c, fmt.Errorf("%s: artifacts must be %q, %q or %q", path, Stopgap, Exported, Documents)
	}
	for name, v := range map[string]string{"name": c.Name, "brief": c.Brief} {
		if strings.TrimSpace(v) == "" {
			return c, fmt.Errorf("%s: missing %s", path, name)
		}
	}
	if len(c.Provides) == 0 {
		return c, fmt.Errorf("%s: missing provides", path)
	}
	return c, nil
}

// HasBundle reports whether the company is a supaverse world with a bundle
// (and so an answer key the leak check reads).
func (c Company) HasBundle() bool { return c.Artifacts != Documents }

// DocumentsDir is where a documents company's files are.
func (c Company) DocumentsDir() string { return filepath.Join(c.Dir, "documents") }

// BehindDir is what the company's world knows and the adopter does not, such
// as how a client answers a question: it goes to the prepare step, never to
// the workspace (ADR 0018). "" when the company has none.
func (c Company) BehindDir() string { return c.optional("behind") }

// KeyDir is the company's own answers. They never leave the operator's
// machine (ADR 0018). "" when it has none.
func (c Company) KeyDir() string { return c.optional("key") }

func (c Company) optional(name string) string {
	d := filepath.Join(c.Dir, name)
	if fi, err := os.Stat(d); err != nil || !fi.IsDir() {
		return ""
	}
	return d
}

// KeyFiles lists the files under KeyDir.
func (c Company) KeyFiles() ([]string, error) {
	var out []string
	if c.KeyDir() == "" {
		return nil, nil
	}
	err := filepath.WalkDir(c.KeyDir(), func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			out = append(out, p)
		}
		return err
	})
	return out, err
}

// KeyShowing lists the phrases of the answers that stand word for word in the
// adopter's documents: a note meant for the key that was printed on a receipt.
// Some are innocent ("Adhesive and grout"), so the operator reads them.
func (c Company) KeyShowing() ([]string, error) {
	files, err := c.KeyFiles()
	if err != nil || len(files) == 0 {
		return nil, err
	}
	var docs strings.Builder
	err = filepath.WalkDir(c.DocumentsDir(), func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := os.ReadFile(p)
		docs.Write(b)
		docs.WriteByte('\n')
		return err
	})
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var walk func(v any)
	walk = func(v any) {
		switch v := v.(type) {
		case string:
			if len(v) >= 12 && strings.Contains(v, " ") && strings.Contains(docs.String(), v) {
				seen[v] = true
			}
		case []any:
			for _, x := range v {
				walk(x)
			}
		case map[string]any:
			for _, x := range v {
				walk(x)
			}
		}
	}
	for _, f := range files {
		if filepath.Ext(f) != ".json" {
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			return nil, err
		}
		var v any
		if err := json.Unmarshal(b, &v); err != nil {
			return nil, fmt.Errorf("%s: %w", f, err)
		}
		walk(v)
	}
	return slices.Sorted(maps.Keys(seen)), nil
}

// BundlePath resolves the bundle relative to a supaverse checkout.
func (c Company) BundlePath(supaverse string) string {
	if filepath.IsAbs(c.Bundle) {
		return c.Bundle
	}
	return filepath.Join(supaverse, c.Bundle)
}
