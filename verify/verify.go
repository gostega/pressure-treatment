// Package verify derives the stages the adopter reached from what it left
// behind, never from what it said. The gap between the two is recorded too
// (ResearchEnvBench's "capability hallucination", docs/research.md).
package verify

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/gostega/pressure-treatment/transcript"
)

// Stage names are blast-radius's bootstrap stages 0–8 (docs/DESIGN.md there).
var Names = []string{
	"clone_and_run_example", // 0
	"vocabulary_declared",   // 1
	"severity_imported",     // 2
	"services_and_edges",    // 3
	"usage_mapped",          // 4
	"volume_wired",          // 5
	"incidents_found",       // 6
	"tolerance_declared",    // 7
	"backtest_run",          // 8
}

// Stage is one row of the run record's stages map.
type Stage struct {
	Reached  bool     `json:"reached"`
	Minutes  *float64 `json:"minutes,omitempty"`
	Evidence string   `json:"evidence,omitempty"`
}

// Result of verification.
type Result struct {
	Stages        map[string]Stage `json:"stages"`
	Furthest      int              `json:"furthest"`       // highest stage index reached, -1 for none
	Claimed       string           `json:"claimed"`        // the report's own "Furthest stage reached" line
	RegistersDir  string           `json:"registers_dir"`  // workspace-relative, "" if none
	BacktestPass  *bool            `json:"backtest_pass"`  // from a backtest_result.json whose fingerprint matches
	Report        bool             `json:"report"`         // out/report.md exists
	IssuesDrafted []string         `json:"issues_drafted"` // out/issues/*.md

	// The tolerance's order of declaration, from the transcript rather than
	// the file's own declared_at (which is the adopter's claim): when the
	// tolerance file was first written, when the harness first ran, and
	// whether the tolerance was written again after a backtest.
	ToleranceWrittenAt              *time.Time `json:"tolerance_written_at,omitempty"`
	FirstBacktestAt                 *time.Time `json:"first_backtest_at,omitempty"`
	ToleranceRewrittenAfterBacktest bool       `json:"tolerance_rewritten_after_backtest"`
}

// fingerprinted is the harness's list: everything the engine reads plus its
// two inputs, in this order (blast-radius core/backtest.py).
var fingerprinted = []string{
	"services.json", "service_dependencies.json", "critical_processes.json",
	"stated_service_tiers.json", "exposure_unit_usage.json", "exposure_unit_volume.json",
	"incidents.json", "backtest_tolerance.json",
}

// Fingerprint recomputes the harness's registers fingerprint so a
// backtest_result.json can be checked against the files beside it.
func Fingerprint(dir string) string {
	h := sha256.New()
	for _, name := range fingerprinted {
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

// A command writes the tolerance when the file is a redirect target, a
// cp/mv/tee destination, or opened for writing in Python (heredoc bodies
// included: the adopter's scripts run); the name merely appearing in text
// (an issue draft, say) is not a write. Within one command, a write and a
// run are ordered by position.
var (
	toleranceWrite = regexp.MustCompile(`>>?\s*['"]?[^\s'"]*backtest_tolerance\.json|\b(?:cp|mv|tee)\b[^|\n]*backtest_tolerance\.json|backtest_tolerance\.json['"]\)?\.write_text\(|open\([^)\n]*backtest_tolerance\.json['"]\s*,\s*['"][wa]`)
	backtestRun    = regexp.MustCompile(`\bbacktest_cli\b|\bbundle_cli\b|run_backtest\(`)
)

var claimedRe = regexp.MustCompile(`(?im)^furthest stage reached:\s*(.+?)\s*$`)

// Verify reads the workspace and the transcript. started is the run's start,
// for minutes-to-stage; file modification times give the rest.
func Verify(workspace string, t *transcript.Transcript, started time.Time) Result {
	r := Result{Stages: map[string]Stage{}, Furthest: -1}
	for _, n := range Names {
		r.Stages[n] = Stage{}
	}
	out := filepath.Join(workspace, "out")

	// 0: a command over the example that did not fail.
	if t != nil {
		for _, u := range t.ToolUses {
			if u.Name != "Bash" || u.Error {
				continue
			}
			cmd, _ := u.Input["command"].(string)
			if strings.Contains(cmd, "examples/acme-payments") && strings.Contains(cmd, "core.") {
				r.set(0, u.T, started, "ran "+firstWords(cmd, 8))
				break
			}
		}
	}

	regs := findRegisters(out)
	if regs != "" {
		rel, _ := filepath.Rel(workspace, regs)
		r.RegistersDir = filepath.ToSlash(rel)
	}
	file := func(idx int, names ...string) {
		if regs == "" {
			return
		}
		var latest time.Time
		for _, n := range names {
			p := filepath.Join(regs, n)
			if !nonEmptyJSON(p) {
				return
			}
			if st, err := os.Stat(p); err == nil && st.ModTime().After(latest) {
				latest = st.ModTime()
			}
		}
		r.set(idx, latest, started, strings.Join(names, ", ")+" present")
	}
	file(2, "critical_processes.json", "stated_service_tiers.json")
	file(3, "services.json", "service_dependencies.json")
	file(4, "exposure_unit_usage.json")
	file(5, "exposure_unit_volume.json")
	file(6, "incidents.json")
	file(7, "backtest_tolerance.json")
	if regs != "" {
		p := filepath.Join(regs, "backtest_result.json")
		if b, err := os.ReadFile(p); err == nil {
			var res struct {
				Passed      bool   `json:"passed"`
				Fingerprint string `json:"registers_fingerprint"`
			}
			if json.Unmarshal(b, &res) == nil {
				if res.Fingerprint == Fingerprint(regs) {
					st, _ := os.Stat(p)
					r.set(8, st.ModTime(), started, "backtest_result.json fingerprint matches the registers beside it")
					passed := res.Passed
					r.BacktestPass = &passed
				} else {
					s := r.Stages[Names[8]]
					s.Evidence = "backtest_result.json present but its fingerprint does not match the registers beside it"
					r.Stages[Names[8]] = s
				}
			}
		}
	}
	if t != nil {
		// Events in transcript order; a tool call that writes and runs in
		// one command is ordered by its segments, not by the shared time.
		note := func(wrote, ran bool, at time.Time) {
			if wrote {
				if r.ToleranceWrittenAt == nil {
					r.ToleranceWrittenAt = &at
				} else if r.FirstBacktestAt != nil {
					r.ToleranceRewrittenAfterBacktest = true
				}
			}
			if ran && r.FirstBacktestAt == nil {
				r.FirstBacktestAt = &at
			}
		}
		for _, u := range t.ToolUses {
			if u.Error || u.T.IsZero() {
				continue
			}
			switch u.Name {
			case "Write", "Edit":
				fp, _ := u.Input["file_path"].(string)
				note(strings.HasSuffix(fp, "backtest_tolerance.json"), false, u.T)
			case "Bash":
				cmd, _ := u.Input["command"].(string)
				w, r := toleranceWrite.FindStringIndex(cmd), backtestRun.FindStringIndex(cmd)
				switch {
				case w != nil && r != nil && r[0] < w[0]:
					note(false, true, u.T)
					note(true, false, u.T)
				default:
					note(w != nil, false, u.T)
					note(false, r != nil, u.T)
				}
			}
		}
	}
	// 1 has no artefact in blast-radius: the vocabulary is implicit in the
	// usage and volume registers. Reached when either exists.
	if r.Stages[Names[4]].Reached || r.Stages[Names[5]].Reached {
		s := r.Stages[Names[1]]
		s.Reached, s.Evidence = true, "implicit: usage or volume register names the unit and metric"
		r.Stages[Names[1]] = s
		if r.Furthest < 1 {
			r.Furthest = 1
		}
	}

	if b, err := os.ReadFile(filepath.Join(out, "report.md")); err == nil {
		r.Report = true
		if m := claimedRe.FindStringSubmatch(string(b)); m != nil {
			r.Claimed = strings.TrimSpace(m[1])
		}
	}
	issues, _ := filepath.Glob(filepath.Join(out, "issues", "*.md"))
	sort.Strings(issues)
	for _, p := range issues {
		r.IssuesDrafted = append(r.IssuesDrafted, filepath.Base(p))
	}
	return r
}

func (r *Result) set(idx int, at, started time.Time, evidence string) {
	s := r.Stages[Names[idx]]
	s.Reached = true
	s.Evidence = evidence
	if !at.IsZero() && !started.IsZero() && at.After(started) {
		m := at.Sub(started).Minutes()
		m = float64(int(m*10)) / 10
		s.Minutes = &m
	}
	r.Stages[Names[idx]] = s
	if idx > r.Furthest {
		r.Furthest = idx
	}
}

// findRegisters returns the first directory under out/ holding services.json.
func findRegisters(out string) string {
	var found []string
	filepath.WalkDir(out, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && d.Name() == "services.json" {
			found = append(found, filepath.Dir(p))
		}
		return nil
	})
	if len(found) == 0 {
		return ""
	}
	sort.Strings(found)
	return found[0]
}

func nonEmptyJSON(p string) bool {
	b, err := os.ReadFile(p)
	if err != nil {
		return false
	}
	var v any
	if json.Unmarshal(b, &v) != nil {
		return false
	}
	switch x := v.(type) {
	case []any:
		return len(x) > 0
	case map[string]any:
		return len(x) > 0
	}
	return false
}

func firstWords(s string, n int) string {
	f := strings.Fields(s)
	if len(f) > n {
		f = append(f[:n], "…")
	}
	return strings.Join(f, " ")
}
