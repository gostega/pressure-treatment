// Package verify derives the stages the adopter reached from what it left
// behind, never from what it said. The gap between the two is recorded too
// (ResearchEnvBench's "capability hallucination", docs/research.md).
package verify

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/gostega/pressure-treatment/instance"
	"github.com/gostega/pressure-treatment/target"
	"github.com/gostega/pressure-treatment/transcript"
)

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
	BacktestPass  *bool            `json:"backtest_pass"`  // the product's own verdict, from a result file that verified
	Report        bool             `json:"report"`         // out/report.md exists
	IssuesDrafted []string         `json:"issues_drafted"` // out/issues/*.md
	// DraftsGarbled are the drafts whose Kind is neither of the template's
	// two: the adopter's shell quoting has moved text between the headings
	// (jat-util run 2026-12-23-…-01, all five), and the intended text is in
	// the transcript.
	DraftsGarbled []string `json:"drafts_garbled,omitempty"`

	// The target's preregistration, from the transcript (blast-radius: the
	// backtest tolerance): when the file was first written, when the
	// product's check first ran, and whether the file was written again
	// after a check had run. The JSON names are blast-radius's, kept so the
	// run record's schema does not change.
	ToleranceWrittenAt              *time.Time `json:"tolerance_written_at,omitempty"`
	FirstBacktestAt                 *time.Time `json:"first_backtest_at,omitempty"`
	ToleranceRewrittenAfterBacktest bool       `json:"tolerance_rewritten_after_backtest"`

	names []string
}

var kindRe = regexp.MustCompile(`(?mi)^\*\*Kind:\*\*\s*(bug|feature request)\b`)

// writeRe matches a command that writes file: a redirect target, a
// cp/mv/tee destination, or opened for writing in Python (heredoc bodies
// included: the adopter's scripts run); the name merely appearing in text
// (an issue draft, say) is not a write.
func writeRe(file string) *regexp.Regexp {
	f := regexp.QuoteMeta(file)
	return regexp.MustCompile(`>>?\s*['"]?[^\s'"]*` + f + `|\b(?:cp|mv|tee)\b[^|\n]*` + f + `|` + f + `['"]\)?\.write_text\(|open\([^)\n]*` + f + `['"]\s*,\s*['"][wa]`)
}

var claimedRe = regexp.MustCompile(`(?im)^furthest stage reached:\s*(.+?)\s*$`)

// Verify reads the workspace and the transcript against the target's
// stages. started is the run's start, for minutes-to-stage; file
// modification times give the rest.
func Verify(tg target.Target, workspace string, t *transcript.Transcript, started time.Time) Result {
	return VerifyWith(tg, workspace, t, started, nil)
}

// VerifyWith is Verify with the instance check's report, for a target
// whose stages include instance evidence. A nil report leaves those
// stages unreached.
func VerifyWith(tg target.Target, workspace string, t *transcript.Transcript, started time.Time, inst *instance.Report) Result {
	r := Result{Stages: map[string]Stage{}, Furthest: -1, names: tg.Names()}
	for _, n := range r.names {
		r.Stages[n] = Stage{}
	}
	out := filepath.Join(workspace, "out")

	regs := ""
	if tg.RegistersMarker != "" {
		regs = findRegisters(out, tg.RegistersMarker)
	}
	if regs != "" {
		rel, _ := filepath.Rel(workspace, regs)
		r.RegistersDir = filepath.ToSlash(rel)
	}

	for idx, st := range tg.Stages {
		switch {
		case len(st.Command) > 0:
			// A command containing every string that did not fail.
			if t == nil {
				continue
			}
			for _, u := range t.ToolUses {
				if u.Name != "Bash" || u.Error {
					continue
				}
				cmd, _ := u.Input["command"].(string)
				if containsAll(cmd, st.Command) {
					r.set(idx, u.T, started, "ran "+firstWords(cmd, 8))
					break
				}
			}
		case len(st.Files) > 0:
			if regs == "" {
				continue
			}
			var latest time.Time
			ok := true
			for _, n := range st.Files {
				p := filepath.Join(regs, n)
				if !nonEmptyJSON(p) {
					ok = false
					break
				}
				if fi, err := os.Stat(p); err == nil && fi.ModTime().After(latest) {
					latest = fi.ModTime()
				}
			}
			if ok {
				r.set(idx, latest, started, strings.Join(st.Files, ", ")+" present")
			}
		case st.Result != nil:
			if regs == "" {
				continue
			}
			r.result(idx, st.Name, *st.Result, filepath.Join(regs, st.Result.File), regs, started)
		case st.Instance:
			switch {
			case inst == nil:
			case inst.Error != "":
				s := r.Stages[st.Name]
				s.Evidence = "instance check: " + inst.Error
				r.Stages[st.Name] = s
			default:
				is := inst.Stages[st.Name]
				if !is.Reached {
					s := r.Stages[st.Name]
					s.Evidence = is.Evidence
					r.Stages[st.Name] = s
					continue
				}
				var at time.Time
				if is.At != nil {
					at = *is.At
				}
				r.set(idx, at, started, "instance on "+inst.Database+": "+is.Evidence)
			}
		}
	}

	if p := tg.Preregistration; p != nil && t != nil {
		r.preregistration(*p, t)
	}

	// Implied stages have no artefact of their own: reached when any of
	// the stages they name is.
	for idx, st := range tg.Stages {
		if len(st.ImpliedBy) == 0 {
			continue
		}
		for _, n := range st.ImpliedBy {
			if r.Stages[n].Reached {
				s := r.Stages[st.Name]
				s.Reached, s.Evidence = true, st.Evidence
				if s.Evidence == "" {
					s.Evidence = "implied by " + n
				}
				r.Stages[st.Name] = s
				if r.Furthest < idx {
					r.Furthest = idx
				}
				break
			}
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
		if b, err := os.ReadFile(p); err != nil || !kindRe.Match(b) {
			r.DraftsGarbled = append(r.DraftsGarbled, filepath.Base(p))
		}
	}
	return r
}

// result reaches a stage from a result file the product wrote: when it has
// a fingerprint, only if the fingerprint matches the files beside it.
func (r *Result) result(idx int, name string, res target.Result, p, regs string, started time.Time) {
	b, err := os.ReadFile(p)
	if err != nil {
		return
	}
	var doc map[string]any
	if json.Unmarshal(b, &doc) != nil {
		return
	}
	evidence := res.File + " present"
	if fp := res.Fingerprint; fp != nil {
		got, _ := doc[fp.Field].(string)
		if got != fp.Compute(regs) {
			s := r.Stages[name]
			s.Evidence = res.File + " present but its fingerprint does not match the registers beside it"
			r.Stages[name] = s
			return
		}
		evidence = res.File + " fingerprint matches the registers beside it"
	}
	fi, _ := os.Stat(p)
	r.set(idx, fi.ModTime(), started, evidence)
	if res.Passed != "" {
		if v, ok := doc[res.Passed].(bool); ok {
			r.BacktestPass = &v
		} else {
			f := false
			r.BacktestPass = &f
		}
	}
}

// preregistration orders the declaration file's writes against runs of the
// product's check, from the transcript rather than any date the file
// carries (which is the adopter's claim).
func (r *Result) preregistration(p target.Preregistration, t *transcript.Transcript) {
	write, run := writeRe(p.File), regexp.MustCompile(p.Run)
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
			note(strings.HasSuffix(fp, p.File), false, u.T)
		case "Bash":
			// Within one command, writes and runs are ordered by position:
			// every match of both, so write && run && rewrite is a rewrite.
			cmd, _ := u.Input["command"].(string)
			type event struct {
				at    int
				wrote bool
			}
			var evs []event
			for _, m := range write.FindAllStringIndex(cmd, -1) {
				evs = append(evs, event{m[0], true})
			}
			for _, m := range run.FindAllStringIndex(cmd, -1) {
				evs = append(evs, event{m[0], false})
			}
			sort.SliceStable(evs, func(i, j int) bool { return evs[i].at < evs[j].at })
			for _, e := range evs {
				note(e.wrote, !e.wrote, u.T)
			}
		}
	}
}

func containsAll(s string, subs []string) bool {
	for _, sub := range subs {
		if !strings.Contains(s, sub) {
			return false
		}
	}
	return true
}

// Names are the stage names in the target's order.
func (r Result) Names() []string { return r.names }

func (r *Result) set(idx int, at, started time.Time, evidence string) {
	s := r.Stages[r.names[idx]]
	s.Reached = true
	s.Evidence = evidence
	if !at.IsZero() && !started.IsZero() && at.After(started) {
		m := at.Sub(started).Minutes()
		m = float64(int(m*10)) / 10
		s.Minutes = &m
	}
	r.Stages[r.names[idx]] = s
	if idx > r.Furthest {
		r.Furthest = idx
	}
}

// findRegisters returns the first directory under out/ holding the marker.
func findRegisters(out, marker string) string {
	var found []string
	filepath.WalkDir(out, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && d.Name() == marker {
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
