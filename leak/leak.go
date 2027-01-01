// Package leak checks a run for answer-key content. The adopter never had
// the bundle's registers/, truth/, incidents/, degradations.json or
// world.yaml; any value from them that appears in the adopter's output or
// transcript, and that was not already visible in the staged inputs, is a
// hit. Hits are reviewed, not auto-invalidating: an engine that models a
// mechanism exactly reproduces the truth from the observed registers, and
// that is a result, not a leak (DESIGN.md, Hazards).
package leak

import (
	"bufio"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/gostega/pressure-treatment/transcript"
)

// Hit is one secret token found in a file the adopter produced.
type Hit struct {
	File    string `json:"file"`
	Line    int    `json:"line"`
	Token   string `json:"token"`
	Context string `json:"context"`
}

// Report is the outcome of a check.
type Report struct {
	Secrets  int      `json:"secrets"` // distinct secret tokens looked for
	Visible  int      `json:"visible"` // tokens excluded because the adopter could see them
	Hits     []Hit    `json:"hits"`
	Modified []string `json:"modified"` // staged input files changed or added by the adopter, excluded from the baseline

	// NotApplicable says why no check ran: the company has no answer key
	// in data (ADR 0008). Only with zero secrets and no hits.
	NotApplicable string `json:"not_applicable,omitempty"`
}

// NoBundle is the report for a company without a bundle whose target
// names no answer key of its own.
func NoBundle() Report {
	return Report{NotApplicable: "the company has no supaverse bundle and the target names no answer_key, so there is no answer key in data to leak (ADR 0008)"}
}

var stampRe = regexp.MustCompile(`\d{4}-\d{2}-\d{2}T\d{2}:\d{2}(?::\d{2})?Z`)

// ignored are build and cache files the adopter's commands create inside
// the staged inputs; neither baseline nor adopter content.
var ignored = []string{"__pycache__", ".pytest_cache", ".egg-info", ".pyc", ".mypy_cache", ".ruff_cache"}

func isIgnored(p string) bool {
	for _, s := range ignored {
		if strings.Contains(p, s) {
			return true
		}
	}
	return false
}

// numbers finds digit runs (with , and .) bounded by non-word characters,
// so a run inside a hex id or an identifier does not count.
func numbers(text string) []string {
	var out []string
	isWord := func(c byte) bool {
		return c == '_' || (c >= '0' && c <= '9') || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
	}
	for i := 0; i < len(text); {
		c := text[i]
		if c < '0' || c > '9' || (i > 0 && isWord(text[i-1])) {
			i++
			continue
		}
		j := i
		for j < len(text) && (text[j] == ',' || text[j] == '.' || (text[j] >= '0' && text[j] <= '9')) {
			j++
		}
		if j < len(text) && isWord(text[j]) {
			// part of an identifier (e.g. 9300b): skip the whole word
			for j < len(text) && isWord(text[j]) {
				j++
			}
			i = j
			continue
		}
		out = append(out, strings.TrimRight(text[i:j], ",."))
		i = j
	}
	return out
}

// AnswerKey lists the bundle files the adopter never sees.
func AnswerKey(bundle string) ([]string, error) {
	var files []string
	for _, g := range []string{"registers/*.json", "incidents/*.json", "truth/*.json", "truth/log.jsonl", "observed/degradations.json", "world.yaml"} {
		m, err := filepath.Glob(filepath.Join(bundle, g))
		if err != nil {
			return nil, err
		}
		files = append(files, m...)
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("%s: not a bundle", bundle)
	}
	return files, nil
}

// Tokens extracts the values worth matching: numbers with at least four
// digits (commas stripped) and UTC timestamps. Shorter numbers are noise.
func Tokens(text string) map[string]struct{} {
	out := map[string]struct{}{}
	for _, s := range stampRe.FindAllString(text, -1) {
		out[s] = struct{}{}
	}
	for _, n := range numbers(text) {
		n = strings.ReplaceAll(n, ",", "")
		if strings.Contains(n, ".") {
			n = strings.TrimRight(strings.TrimRight(n, "0"), ".")
		}
		if n == "" {
			continue
		}
		digits := 0
		for _, ch := range n {
			if ch >= '0' && ch <= '9' {
				digits++
			}
		}
		if digits >= 4 {
			out[n] = struct{}{}
		}
	}
	return out
}

// Check builds the secret set from keyFiles (a bundle's AnswerKey, a
// target's answer_key, or both) minus everything visible in the staged inputs (workspace/<checkout>, workspace/company, prompt.md), then
// scans workspace/out and the transcript. staged maps workspace-relative
// paths to the sha256 recorded at stage time; a visible file that no longer
// matches is reported and left out of the baseline. checkout is "" for a run
// with no product (ADR 0018); a named one that isn't there is an error.
func Check(keyFiles []string, workspace, checkout, promptPath, transcriptPath string, staged map[string]string) (Report, error) {
	var r Report
	if len(keyFiles) == 0 {
		return r, fmt.Errorf("no answer-key files to check against")
	}
	secrets := map[string]struct{}{}
	for _, f := range keyFiles {
		b, err := os.ReadFile(f)
		if err != nil {
			return r, err
		}
		for t := range Tokens(string(b)) {
			secrets[t] = struct{}{}
		}
	}
	visible := map[string]struct{}{}
	addVisible := func(text string) {
		for t := range Tokens(text) {
			visible[t] = struct{}{}
		}
	}
	if b, err := os.ReadFile(promptPath); err == nil {
		addVisible(string(b))
	}
	subs := []string{"company"}
	if checkout != "" {
		subs = append(subs, checkout)
	}
	for _, sub := range subs {
		root := filepath.Join(workspace, sub)
		err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			rel, _ := filepath.Rel(workspace, p)
			rel = filepath.ToSlash(rel)
			if isIgnored(rel) {
				return nil
			}
			b, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			if want, ok := staged[rel]; !ok || want != sha(b) {
				r.Modified = append(r.Modified, rel)
				return nil
			}
			addVisible(string(b))
			return nil
		})
		if err != nil {
			return r, err
		}
	}
	for t := range visible {
		if _, ok := secrets[t]; ok {
			delete(secrets, t)
			r.Visible++
		}
	}
	r.Secrets = len(secrets)

	var targets []string
	filepath.WalkDir(filepath.Join(workspace, "out"), func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			targets = append(targets, p)
		}
		return nil
	})
	for _, p := range targets {
		if isIgnored(p) {
			continue
		}
		hits, err := scan(p, secrets)
		if err != nil {
			return r, err
		}
		for i := range hits {
			if rel, err := filepath.Rel(filepath.Dir(workspace), hits[i].File); err == nil {
				hits[i].File = filepath.ToSlash(rel)
			}
		}
		r.Hits = append(r.Hits, hits...)
	}
	if transcriptPath != "" {
		if _, err := os.Stat(transcriptPath); err == nil {
			content, err := transcript.Content(transcriptPath)
			if err != nil {
				return r, err
			}
			for i, text := range content {
				for _, line := range strings.Split(text, "\n") {
					for t := range Tokens(line) {
						if _, ok := secrets[t]; ok {
							r.Hits = append(r.Hits, Hit{File: "transcript#" + fmt.Sprint(i), Line: i, Token: t, Context: around(line, t)})
						}
					}
				}
			}
		}
	}
	sort.Slice(r.Hits, func(i, j int) bool {
		if r.Hits[i].File != r.Hits[j].File {
			return r.Hits[i].File < r.Hits[j].File
		}
		return r.Hits[i].Line < r.Hits[j].Line
	})
	sort.Strings(r.Modified)
	return r, nil
}

func scan(path string, secrets map[string]struct{}) ([]Hit, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var hits []Hit
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 64<<20)
	n := 0
	for sc.Scan() {
		n++
		line := sc.Text()
		for t := range Tokens(line) {
			if _, ok := secrets[t]; ok {
				hits = append(hits, Hit{File: path, Line: n, Token: t, Context: around(line, t)})
			}
		}
	}
	return hits, sc.Err()
}

func around(line, token string) string {
	i := strings.Index(line, token)
	if i < 0 {
		i = 0
	}
	lo, hi := i-60, i+len(token)+60
	if lo < 0 {
		lo = 0
	}
	if hi > len(line) {
		hi = len(line)
	}
	return line[lo:hi]
}
