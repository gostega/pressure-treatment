// Package transcript reads the adopter's session as Claude Code's stream-json
// output, one JSON object per line, each augmented by the runner with `pt_t`
// (the wall-clock time the line arrived). It exposes what the run record and
// the audit need: tool calls in order with their times, failures, the final
// cost, and the reads and commands that would invalidate a run.
package transcript

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// ToolUse is one tool call by the adopter.
type ToolUse struct {
	ID     string
	Name   string
	Input  map[string]any
	T      time.Time
	Error  bool   // the matching tool_result reported is_error
	Result string // the tool_result's text, for audits that need what came back
}

// Final is the stream's closing result line.
type Final struct {
	Subtype    string  `json:"subtype"`
	IsError    bool    `json:"is_error"`
	NumTurns   int     `json:"num_turns"`
	DurationMS int64   `json:"duration_ms"`
	CostUSD    float64 `json:"total_cost_usd"`
}

// Transcript is a parsed session.
type Transcript struct {
	Model    string // from the first assistant message
	ToolUses []ToolUse
	Final    *Final
	Started  time.Time
	Finished time.Time
	Lines    int
}

type line struct {
	Type string `json:"type"`
	PtT  string `json:"pt_t"`
	// Message is an object on assistant and user lines, and plain text on
	// some system ones (permission_denied), so it is decoded by type.
	Message json.RawMessage `json:"message"`
	Final
}

type message struct {
	Model   string          `json:"model"`
	Content json.RawMessage `json:"content"`
}

type block struct {
	Type      string          `json:"type"`
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Input     map[string]any  `json:"input"`
	ToolUseID string          `json:"tool_use_id"`
	IsError   bool            `json:"is_error"`
	Content   json.RawMessage `json:"content"`
}

func resultText(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var parts []struct {
		Text string `json:"text"`
	}
	if json.Unmarshal(raw, &parts) == nil {
		var b strings.Builder
		for _, p := range parts {
			b.WriteString(p.Text)
			b.WriteString("\n")
		}
		return b.String()
	}
	return ""
}

// Parse reads <run>/transcript.jsonl.
func Parse(path string) (*Transcript, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	t := &Transcript{}
	byID := map[string]int{}
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 64<<20)
	for sc.Scan() {
		raw := sc.Bytes()
		if len(strings.TrimSpace(string(raw))) == 0 {
			continue
		}
		t.Lines++
		var l line
		if err := json.Unmarshal(raw, &l); err != nil {
			return nil, fmt.Errorf("%s line %d: %w", path, t.Lines, err)
		}
		at, _ := time.Parse(time.RFC3339Nano, l.PtT)
		if t.Started.IsZero() && !at.IsZero() {
			t.Started = at
		}
		if !at.IsZero() {
			t.Finished = at
		}
		var msg message
		if (l.Type == "assistant" || l.Type == "user") && len(l.Message) > 0 {
			if err := json.Unmarshal(l.Message, &msg); err != nil {
				return nil, fmt.Errorf("%s line %d: message: %w", path, t.Lines, err)
			}
		}
		if l.Type == "assistant" && t.Model == "" {
			t.Model = msg.Model
		}
		switch l.Type {
		case "assistant", "user":
			var blocks []block
			if len(msg.Content) > 0 && msg.Content[0] == '[' {
				if err := json.Unmarshal(msg.Content, &blocks); err != nil {
					continue // a plain string content; nothing to record
				}
			}
			for _, b := range blocks {
				switch b.Type {
				case "tool_use":
					byID[b.ID] = len(t.ToolUses)
					t.ToolUses = append(t.ToolUses, ToolUse{ID: b.ID, Name: b.Name, Input: b.Input, T: at})
				case "tool_result":
					if i, ok := byID[b.ToolUseID]; ok {
						t.ToolUses[i].Error = b.IsError
						t.ToolUses[i].Result = resultText(b.Content)
					}
				}
			}
		case "result":
			fin := l.Final
			t.Final = &fin
		}
	}
	return t, sc.Err()
}

// Audit is what the transcript says about the rules the adopter was under.
type Audit struct {
	ToolCalls     int      `json:"tool_calls"`
	ShellCommands int      `json:"shell_commands"` // Bash calls split on ; && ||: closer to "things done" than tool calls
	Failed        int      `json:"failed_tool_calls"`
	SourceReads   []string `json:"source_reads"` // tool calls that read the target's source
	Escapes       []string `json:"escapes"`      // tool calls that touched a forbidden path
}

var (
	readingCommand = regexp.MustCompile(`\b(cat|sed|head|tail|less|more|grep|rg|awk|bat|wc|nl|view|vim?|nano|strings|diff|open\(|read_text\(|read_bytes\()`)
	absPath        = regexp.MustCompile("/[^\\s'\"`;|&)(<>]+")
	relPath        = regexp.MustCompile("(?:^|[\\s'\"=(])((?:\\.\\./)+[^\\s'\"`;|&)(<>]*)")
	cmdSplit       = regexp.MustCompile(`;|&&|\|\|`)
	searchCmd      = regexp.MustCompile(`\b(grep|rg|ag|ack)\b`)
	cdCmd          = regexp.MustCompile(`^\s*cd(?:\s+(\S+))?\s*$`)
	heredoc        = regexp.MustCompile(`<<-?\s*'?"?(\w+)'?"?`)
)

// Segments splits a shell command into the commands it runs: on newlines
// and on ; && ||, with heredoc bodies kept out (a file's contents are not
// commands). The segment that opens a heredoc keeps its first line only.
func Segments(cmd string) []string {
	var out []string
	var skipUntil string
	for _, line := range strings.Split(cmd, "\n") {
		if skipUntil != "" {
			if strings.TrimSpace(line) == skipUntil {
				skipUntil = ""
			}
			continue
		}
		if m := heredoc.FindStringSubmatch(line); m != nil {
			skipUntil = m[1]
		}
		for _, seg := range cmdSplit.Split(line, -1) {
			if strings.TrimSpace(seg) != "" {
				out = append(out, seg)
			}
		}
	}
	return out
}

// Source is the code the adopter may run but not read: Dir is its path as
// the adopter saw it, Rel its path inside the product checkout (blast-radius:
// "core"), Ext the extension that makes a file source ("" for any file).
type Source struct {
	Dir, Rel, Ext string
}

// root reports whether the source is the whole checkout ("."): every file
// with the extension, wherever it is.
func (s Source) root() bool { return filepath.Clean(s.Rel) == "." }

// patterns are the two shell-text patterns for a source tree: a command
// naming source, however spelt (core/<anything>.py, core/*.py, core/*),
// and grep/rg output lines naming a source file ("core/exposure.py:12:...").
func (s Source) patterns() (named, hit *regexp.Regexp) {
	rel := regexp.QuoteMeta(filepath.ToSlash(filepath.Clean(s.Rel)))
	ext := regexp.QuoteMeta(s.Ext)
	file := `[^\s'"` + "`" + `;|&)(<>]*` + ext
	if s.Ext == "" {
		file = `[^\s'"` + "`" + `;|&)(<>]+`
	}
	if s.root() {
		// The whole checkout (issue #11): any path naming a file with the
		// extension, at any depth; target.Load requires one.
		named = regexp.MustCompile(file + `\b`)
		hit = regexp.MustCompile(`(?m)^(?:\./)?(?:[A-Za-z0-9_.-]+/)*[A-Za-z0-9_]+` + ext + `[:-]`)
		return named, hit
	}
	named = regexp.MustCompile(`\b` + rel + `/(?:` + file + `|\*)`)
	hit = regexp.MustCompile(`(?m)^(?:\./)?` + rel + `/[A-Za-z0-9_]+` + ext + `[:-]`)
	return named, hit
}

// Audit checks every tool call against the workspace. src is the target's
// source tree; workspace is the one tree the
// adopter may touch; forbidden are path prefixes it must never touch (the
// sibling repos, this repo).
//
// An escape is an absolute path under a forbidden prefix, or any path with
// `..` that resolves outside the workspace. allowed are roots beyond the
// workspace that are the adopter's as well (a target's prompt.outside_roots):
// a path under one, and under no forbidden prefix, is not an escape. Relative paths are resolved
// against a shell working directory the audit tracks: it starts at the
// workspace and follows `cd` segments across tool calls, as Claude Code's
// shell does; a `cd` the audit cannot resolve resets it to the workspace.
//
// A source read is a Read, Edit or Write of a source file; a Grep rooted at
// the source tree or at an ancestor whose result names a source file; or a
// shell command that names source (blast-radius: `core/x.py`, `core/*.py`,
// `core/*`, including inside a Python one-liner) together with something
// that prints it, or a search rooted above the tree whose output lines name
// a source file. Running it (`python3 -m core.x`) is allowed. This is a
// heuristic (ADR 0006).
func (t *Transcript) Audit(src Source, workspace string, forbidden, allowed []string) Audit {
	a := Audit{ToolCalls: len(t.ToolUses)}
	ws := filepath.Clean(workspace)
	core := filepath.Clean(src.Dir)
	corePy, coreHit := src.patterns()
	inside := func(p string) bool { return p == ws || strings.HasPrefix(p, ws+"/") }
	underForbidden := func(p string) bool {
		for _, fb := range forbidden {
			fb = filepath.Clean(fb)
			if fb != "" && fb != "/" && (p == fb || strings.HasPrefix(p, fb+"/")) {
				return true
			}
		}
		return false
	}
	ok := func(p string) bool {
		if inside(p) {
			return true
		}
		if underForbidden(p) {
			return false
		}
		for _, al := range allowed {
			al = filepath.Clean(al)
			if al == "/" || p == al || strings.HasPrefix(p, al+"/") {
				return true
			}
		}
		return false
	}
	cwd := ws
	resolveIn := func(dir, p string) string {
		if filepath.IsAbs(p) {
			return filepath.Clean(p)
		}
		return filepath.Join(dir, p)
	}
	resolve := func(p string) string { return resolveIn(ws, p) }
	for _, u := range t.ToolUses {
		if u.Error {
			a.Failed++
		}
		desc := fmt.Sprintf("%s %s", u.Name, short(u.Input))
		escaped := false
		for _, v := range stringsIn(u.Input) {
			for _, raw := range absPath.FindAllString(v, -1) {
				if p := filepath.Clean(raw); !inside(p) && underForbidden(p) {
					escaped = true
				}
			}
		}
		if u.Name == "Bash" {
			cmd, _ := u.Input["command"].(string)
			for _, seg := range Segments(cmd) {
				if m := cdCmd.FindStringSubmatch(seg); m != nil {
					switch target := strings.Trim(m[1], `'"`); {
					case target == "" || target == "~" || strings.HasPrefix(target, "$"):
						cwd = ws
					default:
						cwd = resolveIn(cwd, target)
					}
					if !inside(cwd) && underForbidden(cwd) {
						escaped = true
					}
					continue
				}
				for _, m := range relPath.FindAllStringSubmatch(seg, -1) {
					if p := resolveIn(cwd, m[1]); !ok(p) {
						escaped = true
					}
				}
			}
		} else {
			for _, v := range stringsIn(u.Input) {
				for _, m := range relPath.FindAllStringSubmatch(v, -1) {
					if p := resolve(m[1]); !ok(p) {
						escaped = true
					}
				}
			}
		}
		switch u.Name {
		case "Read", "Grep", "Edit", "Write", "Glob":
			p, _ := u.Input["file_path"].(string)
			if p == "" {
				p, _ = u.Input["path"].(string)
			}
			if p != "" {
				r := resolve(p)
				if !ok(r) {
					escaped = true
				}
				switch {
				case u.Name == "Glob":
				case strings.HasPrefix(r, core+"/") && strings.HasSuffix(r, src.Ext):
					a.SourceReads = append(a.SourceReads, desc)
				case u.Name == "Grep" && src.root() && (r == core || strings.HasPrefix(r, core+"/")):
					// The whole checkout is not all source: a Grep there
					// counts when its result names a source file.
					if coreHit.MatchString(u.Result) {
						a.SourceReads = append(a.SourceReads, desc)
					}
				case u.Name == "Grep" && (r == core || strings.HasPrefix(r, core+"/")):
					a.SourceReads = append(a.SourceReads, desc)
				case u.Name == "Grep" && strings.HasPrefix(core, r+"/") && coreHit.MatchString(u.Result):
					a.SourceReads = append(a.SourceReads, desc)
				}
			} else if u.Name == "Grep" && coreHit.MatchString(u.Result) {
				a.SourceReads = append(a.SourceReads, desc) // rooted at the working directory, above core/
			}
		case "Bash":
			cmd, _ := u.Input["command"].(string)
			a.ShellCommands += len(Segments(cmd))
			switch {
			case corePy.MatchString(cmd) && readingCommand.MatchString(cmd):
				a.SourceReads = append(a.SourceReads, desc)
			case searchCmd.MatchString(cmd) && coreHit.MatchString(u.Result):
				a.SourceReads = append(a.SourceReads, desc)
			}
		}
		if escaped {
			a.Escapes = append(a.Escapes, desc)
		}
	}
	return a
}

// Content re-reads the transcript and returns only what the adopter wrote
// or was shown: assistant text, tool inputs, tool results. Stream metadata
// (token counts, ids, timings) is left out so the leak check does not match
// numbers the adopter never saw.
func Content(path string) ([]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out []string
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 64<<20)
	for sc.Scan() {
		var l struct {
			Type    string `json:"type"`
			Result  string `json:"result"`
			Message struct {
				Content json.RawMessage `json:"content"`
			} `json:"message"`
		}
		if json.Unmarshal(sc.Bytes(), &l) != nil {
			continue
		}
		if l.Result != "" {
			out = append(out, l.Result)
		}
		if l.Type != "assistant" && l.Type != "user" {
			continue
		}
		if len(l.Message.Content) > 0 && l.Message.Content[0] == '"' {
			var s string
			if json.Unmarshal(l.Message.Content, &s) == nil {
				out = append(out, s)
			}
			continue
		}
		var blocks []struct {
			Type    string          `json:"type"`
			Text    string          `json:"text"`
			Input   map[string]any  `json:"input"`
			Content json.RawMessage `json:"content"`
		}
		if json.Unmarshal(l.Message.Content, &blocks) != nil {
			continue
		}
		for _, b := range blocks {
			if b.Text != "" {
				out = append(out, b.Text)
			}
			out = append(out, stringsIn(b.Input)...)
			if len(b.Content) > 0 {
				var s string
				if json.Unmarshal(b.Content, &s) == nil {
					out = append(out, s)
					continue
				}
				var parts []struct {
					Text string `json:"text"`
				}
				if json.Unmarshal(b.Content, &parts) == nil {
					for _, p := range parts {
						out = append(out, p.Text)
					}
				}
			}
		}
	}
	return out, sc.Err()
}

func stringsIn(m map[string]any) []string {
	var out []string
	for _, v := range m {
		if s, ok := v.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

func short(m map[string]any) string {
	for _, k := range []string{"command", "file_path", "path", "pattern"} {
		if s, ok := m[k].(string); ok {
			if len(s) > 120 {
				s = s[:120] + "…"
			}
			return strings.ReplaceAll(s, "\n", " ")
		}
	}
	return ""
}
