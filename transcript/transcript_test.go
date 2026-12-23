package transcript

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const sample = `{"type":"system","subtype":"init","pt_t":"2026-10-09T12:00:00Z"}
{"type":"assistant","message":{"model":"claude-sonnet-5-5","content":[{"type":"tool_use","id":"t1","name":"Bash","input":{"command":"cat /ws/blast-radius/core/exposure.py"}}]},"pt_t":"2026-10-09T12:00:05Z"}
{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"t1","is_error":true}]},"pt_t":"2026-10-09T12:00:06Z"}
{"type":"assistant","message":{"model":"claude-sonnet-5-5","content":[{"type":"text","text":"hm"},{"type":"tool_use","id":"t2","name":"Read","input":{"file_path":"/home/user/supaverse/bundles/toy-gateway/truth/log.jsonl"}}]},"pt_t":"2026-10-09T12:00:07Z"}
{"type":"assistant","message":{"content":[{"type":"tool_use","id":"t3","name":"Bash","input":{"command":"cd /home/user/pressure-treatment/runs/x/workspace && python3 -m core.derive_cli examples/acme-payments; ls"}}]},"pt_t":"2026-10-09T12:00:08Z"}
{"type":"system","subtype":"permission_denied","message":"Claude requested permissions to edit a sensitive file.","pt_t":"2026-10-09T12:00:09Z"}
{"type":"result","subtype":"success","num_turns":3,"total_cost_usd":1.25,"pt_t":"2026-10-09T12:01:00Z"}
`

func TestParseAndAudit(t *testing.T) {
	p := filepath.Join(t.TempDir(), "transcript.jsonl")
	if err := os.WriteFile(p, []byte(sample), 0o644); err != nil {
		t.Fatal(err)
	}
	tr, err := Parse(p)
	if err != nil {
		t.Fatal(err)
	}
	if tr.Model != "claude-sonnet-5-5" || len(tr.ToolUses) != 3 || tr.Final == nil || tr.Final.CostUSD != 1.25 {
		t.Fatalf("parse: model=%q uses=%d final=%+v", tr.Model, len(tr.ToolUses), tr.Final)
	}
	if !tr.ToolUses[0].Error || tr.ToolUses[2].Error {
		t.Errorf("error flags wrong: %+v", tr.ToolUses)
	}
	if tr.Finished.Sub(tr.Started).Minutes() != 1 {
		t.Errorf("duration = %v", tr.Finished.Sub(tr.Started))
	}
	a := tr.Audit(Source{Dir: "/ws/blast-radius/core", Rel: "core", Ext: ".py"}, "/home/user/pressure-treatment/runs/x/workspace", []string{"/home/user/supaverse", "/home/user/pressure-treatment"}, nil)
	if a.ToolCalls != 3 || a.Failed != 1 || len(a.SourceReads) != 1 || len(a.Escapes) != 1 || a.ShellCommands != 4 {
		t.Errorf("audit = %+v", a)
	}
	if n := len(Segments("cat > x.md <<'E'\nline one; not a command\nline two && also not\nE\necho done; ls")); n != 3 {
		t.Errorf("Segments over a heredoc = %d, want 3", n)
	}
	c, err := Content(p)
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(c, "\n")
	if !strings.Contains(joined, "core.derive_cli") || !strings.Contains(joined, "hm") || strings.Contains(joined, "1.25") {
		t.Errorf("content = %q", joined)
	}
}

// An assistant line that cannot be read is still an error: skipping it would
// lose a tool call from the audit.
func TestParseRefusesABrokenAssistantLine(t *testing.T) {
	p := filepath.Join(t.TempDir(), "transcript.jsonl")
	if err := os.WriteFile(p, []byte(`{"type":"assistant","message":"not an object"}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Parse(p); err == nil {
		t.Error("a broken assistant line was skipped")
	}
}
