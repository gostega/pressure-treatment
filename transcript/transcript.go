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
	ID    string
	Name  string
	Input map[string]any
	T     time.Time
	Error bool // the matching tool_result reported is_error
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
	Type    string `json:"type"`
	PtT     string `json:"pt_t"`
	Message struct {
		Model   string          `json:"model"`
		Content json.RawMessage `json:"content"`
	} `json:"message"`
	Final
}

type block struct {
	Type      string         `json:"type"`
	ID        string         `json:"id"`
	Name      string         `json:"name"`
	Input     map[string]any `json:"input"`
	ToolUseID string         `json:"tool_use_id"`
	IsError   bool           `json:"is_error"`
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
		if l.Type == "assistant" && t.Model == "" {
			t.Model = l.Message.Model
		}
		switch l.Type {
		case "assistant", "user":
			var blocks []block
			if len(l.Message.Content) > 0 && l.Message.Content[0] == '[' {
				if err := json.Unmarshal(l.Message.Content, &blocks); err != nil {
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
	SourceReads   []string `json:"source_reads"` // tool calls that read blast-radius/core
	Escapes       []string `json:"escapes"`      // tool calls that touched a forbidden path
}

var readingCommand = regexp.MustCompile(`\b(cat|sed|head|tail|less|more|grep|rg|awk|bat|wc|nl|view|vim?|nano|strings|diff)\b`)
var corePy = regexp.MustCompile(`\bcore/[A-Za-z0-9_]+\.py\b`)
var absPath = regexp.MustCompile("/[^\\s'\"`;|&)(<>]+")
var cmdSplit = regexp.MustCompile(`;|&&|\|\|`)

// Audit checks every tool call against the workspace. coreDir is the path of
// blast-radius/core as the adopter saw it; workspace is the one tree the
// adopter may touch; forbidden are path prefixes it must never touch (the
// sibling repos, this repo). An absolute path in any tool input that lies
// under a forbidden prefix and not under the workspace is an escape.
// Running `python3 -m core.x` is allowed; reading core/*.py is not, by
// Read, by Grep, or by a shell command that prints it.
func (t *Transcript) Audit(coreDir, workspace string, forbidden []string) Audit {
	a := Audit{ToolCalls: len(t.ToolUses)}
	ws := filepath.Clean(workspace)
	for _, u := range t.ToolUses {
		if u.Error {
			a.Failed++
		}
		desc := fmt.Sprintf("%s %s", u.Name, short(u.Input))
		escaped := false
		for _, v := range stringsIn(u.Input) {
			for _, raw := range absPath.FindAllString(v, -1) {
				p := filepath.Clean(raw)
				if p == ws || strings.HasPrefix(p, ws+"/") {
					continue
				}
				for _, fb := range forbidden {
					fb = filepath.Clean(fb)
					if fb != "" && fb != "/" && (p == fb || strings.HasPrefix(p, fb+"/")) {
						escaped = true
					}
				}
			}
		}
		if escaped {
			a.Escapes = append(a.Escapes, desc)
		}
		switch u.Name {
		case "Read", "Grep", "Edit", "Write":
			p, _ := u.Input["file_path"].(string)
			if p == "" {
				p, _ = u.Input["path"].(string)
			}
			if p != "" && strings.HasPrefix(filepath.Clean(p), filepath.Clean(coreDir)) && strings.HasSuffix(p, ".py") {
				a.SourceReads = append(a.SourceReads, desc)
			}
			if u.Name == "Grep" && p != "" && strings.HasPrefix(filepath.Clean(p), filepath.Clean(coreDir)) {
				a.SourceReads = append(a.SourceReads, desc)
			}
		case "Bash":
			cmd, _ := u.Input["command"].(string)
			a.ShellCommands += len(cmdSplit.Split(cmd, -1))
			if corePy.MatchString(cmd) && readingCommand.MatchString(cmd) {
				a.SourceReads = append(a.SourceReads, desc)
			}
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
