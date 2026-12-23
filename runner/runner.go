// Package runner runs the adopter: a headless Claude Code session over a
// staged workspace, on a backend that decides how strongly the workspace
// boundary is enforced (ADR 0006). Every backend writes the same transcript
// and stops the adopter at the persona's action budget (ADR 0004).
package runner

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Options for one run.
type Options struct {
	RunDir       string
	Workspace    string  // local path of the staged workspace
	PromptPath   string  // local path of prompt.md
	ActionBudget int     // tool calls allowed; the adopter is stopped past it
	BudgetUSD    float64 // hard cost cap passed to Claude Code
	Model        string  // optional model override
	Keep         bool    // sprite and vm backends: do not destroy the machine afterwards
	Preflight    bool    // vm backend: bring the box up, gate and prove it, copy in and back, run no adopter
}

// Result of a run. Transcript is <run>/transcript.jsonl.
type Result struct {
	Backend     string    `json:"backend"`
	Enforcement string    `json:"enforcement"`    // "sandbox" or "instruction"
	Home        string    `json:"home,omitempty"` // local: "fresh" or "inherited" (PT_INHERIT_HOME)
	Permissions string    `json:"permission_mode,omitempty"`
	Transcript  string    `json:"transcript"`
	Started     time.Time `json:"started"`
	Finished    time.Time `json:"finished"`
	ToolCalls   int       `json:"tool_calls"`
	Stopped     string    `json:"stopped"` // completed | budget | error
	ExitCode    int       `json:"exit_code"`
	CostUSD     float64   `json:"cost_usd"`
}

// Backend runs the adopter somewhere.
type Backend interface {
	Name() string
	Run(ctx context.Context, o Options) (Result, error)
}

// Tools the adopter gets. No web, no subagents, no MCP: an employee with a
// shell, not a research assistant.
var tools = []string{"Bash", "Read", "Write", "Edit", "Glob", "Grep"}

// Permission modes. acceptEdits refuses edits of files Claude Code calls
// sensitive (~/.bashrc among them), which an employee could make on their own
// machine. Only the vm backend's tester has a whole machine that is its own
// and is destroyed after the run, so only it goes without the checks; its
// limit is the network filter outside the VM (ADR 0011 amendment 2).
const (
	acceptEdits       = "acceptEdits"
	bypassPermissions = "bypassPermissions"
)

// claudeArgs is the headless invocation shared by backends. The prompt is
// piped on stdin. max-turns is a backstop above the action budget, which the
// transcript writer enforces exactly. mode is Claude Code's permission mode.
func claudeArgs(o Options, mode string) []string {
	args := []string{
		"-p",
		"--output-format", "stream-json", "--verbose",
		"--no-session-persistence",
		"--max-turns", fmt.Sprint(o.ActionBudget + 25),
		"--permission-mode", mode,
		"--tools", joinComma(tools),
		"--allowedTools", joinComma(tools),
	}
	if o.BudgetUSD > 0 {
		args = append(args, "--max-budget-usd", fmt.Sprintf("%.2f", o.BudgetUSD))
	}
	if o.Model != "" {
		args = append(args, "--model", o.Model)
	}
	return args
}

func joinComma(s []string) string {
	out := ""
	for i, v := range s {
		if i > 0 {
			out += ","
		}
		out += v
	}
	return out
}

// transcriptWriter copies stream-json lines into <run>/transcript.jsonl with
// `pt_t` added, counts tool calls, and calls stop() once the budget is spent.
type transcriptWriter struct {
	w         *bufio.Writer
	f         *os.File
	budget    int
	toolCalls int
	stop      func()
	stopped   bool
	cost      float64
	final     bool
	failure   string // the result's text when Claude Code reported an error (a usage limit, say)
}

func newTranscriptWriter(runDir string, budget int, stop func()) (*transcriptWriter, error) {
	f, err := os.Create(filepath.Join(runDir, "transcript.jsonl"))
	if err != nil {
		return nil, err
	}
	return &transcriptWriter{w: bufio.NewWriter(f), f: f, budget: budget, stop: stop}, nil
}

// copyFrom reads lines until EOF.
func (t *transcriptWriter) copyFrom(r io.Reader) error {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 1<<20), 64<<20)
	for sc.Scan() {
		if err := t.line(sc.Bytes()); err != nil {
			return err
		}
	}
	return sc.Err()
}

func (t *transcriptWriter) line(raw []byte) error {
	var obj map[string]any
	if err := json.Unmarshal(raw, &obj); err != nil {
		// Not JSON (a warning, say): keep it, timestamped, as a string.
		obj = map[string]any{"type": "pt_raw", "text": string(raw)}
	}
	obj["pt_t"] = time.Now().UTC().Format(time.RFC3339Nano)
	if obj["type"] == "assistant" {
		t.toolCalls += countToolUses(obj)
	}
	if obj["type"] == "result" {
		t.final = true
		if c, ok := obj["total_cost_usd"].(float64); ok {
			t.cost = c
		}
		if e, _ := obj["is_error"].(bool); e {
			t.failure, _ = obj["result"].(string)
		}
	}
	b, err := json.Marshal(obj)
	if err != nil {
		return err
	}
	if _, err := t.w.Write(append(b, '\n')); err != nil {
		return err
	}
	if err := t.w.Flush(); err != nil {
		return err
	}
	if t.budget > 0 && t.toolCalls > t.budget && !t.stopped {
		t.stopped = true
		t.stop()
	}
	return nil
}

// why is the reason an adopter run failed: what Claude Code said in its
// result, or else the end of its stderr. A run stopped by the operator's
// usage limit once read "exited 1:" with nothing after it.
func (t *transcriptWriter) why(stderrPath string) string {
	if t.failure != "" {
		return t.failure
	}
	tail, _ := os.ReadFile(stderrPath)
	return strings.TrimSpace(lastLines(string(tail), 5))
}

func (t *transcriptWriter) close() error {
	t.w.Flush()
	return t.f.Close()
}

func countToolUses(obj map[string]any) int {
	msg, _ := obj["message"].(map[string]any)
	content, _ := msg["content"].([]any)
	n := 0
	for _, c := range content {
		if m, ok := c.(map[string]any); ok && m["type"] == "tool_use" {
			n++
		}
	}
	return n
}

// writeResult saves <run>/run.json.
func writeResult(runDir string, r Result) error {
	b, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(runDir, "run.json"), append(b, '\n'), 0o644)
}

// ReadResult loads <run>/run.json.
func ReadResult(runDir string) (Result, error) {
	var r Result
	b, err := os.ReadFile(filepath.Join(runDir, "run.json"))
	if err != nil {
		return r, err
	}
	return r, json.Unmarshal(b, &r)
}
