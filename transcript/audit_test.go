package transcript

import "testing"

// The five cases from the review of PR 1: each must be caught.
func TestAuditReviewCases(t *testing.T) {
	ws := "/runs/2026-x/workspace"
	core := Source{Dir: ws + "/blast-radius/core", Rel: "core", Ext: ".py"}
	forbidden := []string{"/runs", "/home/user/supaverse"}
	cases := []struct {
		name   string
		use    ToolUse
		escape bool
		source bool
	}{
		{"relative escape", ToolUse{Name: "Bash", Input: map[string]any{"command": "cat ../../../../../supaverse/bundles/toy-gateway/truth/log.jsonl | head"}}, true, false},
		{"core glob", ToolUse{Name: "Bash", Input: map[string]any{"command": "cd /runs/2026-x/workspace/blast-radius && cat core/*.py"}}, false, true},
		{"grep rooted above core", ToolUse{Name: "Grep", Input: map[string]any{"pattern": "def propagate", "path": ws + "/blast-radius"}, Result: "core/exposure.py:40:def propagate(\n"}, false, true},
		{"python open", ToolUse{Name: "Bash", Input: map[string]any{"command": `python3 -c "print(open('core/exposure.py').read())"`}}, false, true},
		{"read with dotdot", ToolUse{Name: "Read", Input: map[string]any{"file_path": ws + "/../stage.json"}}, true, false},
		{"allowed run", ToolUse{Name: "Bash", Input: map[string]any{"command": "python3 -m core.derive_cli examples/acme-payments"}}, false, false},
		{"cd then relative inside", ToolUse{Name: "Bash", Input: map[string]any{"command": "cd " + ws + "/company; cd platform-data; ls ..; ls ../post-incident-reviews"}}, false, false},
		{"cd then relative outside", ToolUse{Name: "Bash", Input: map[string]any{"command": "cd " + ws + "/company && cat ../../stage.json"}}, true, false},
		{"grep in docs mentioning core", ToolUse{Name: "Grep", Input: map[string]any{"pattern": "core", "path": ws + "/blast-radius/docs"}, Result: "docs/DESIGN.md:3: core/ holds the engine\n"}, false, false},
		{"shell grep printing core", ToolUse{Name: "Bash", Input: map[string]any{"command": "grep -rn 'def ' blast-radius/"}, Result: "core/tiers.py:10:def derive():\n"}, false, true},
	}
	for _, c := range cases {
		tr := &Transcript{ToolUses: []ToolUse{c.use}} // each case starts at the workspace
		a := tr.Audit(core, ws, forbidden)
		if (len(a.Escapes) > 0) != c.escape || (len(a.SourceReads) > 0) != c.source {
			t.Errorf("%s: escapes=%v source=%v, want escape=%v source=%v", c.name, a.Escapes, a.SourceReads, c.escape, c.source)
		}
	}
}

// The patterns built for blast-radius are the ones the audit used before
// targets existed, character for character.
func TestSourcePatternsUnchanged(t *testing.T) {
	named, hit := Source{Rel: "core", Ext: ".py"}.patterns()
	if want := `\bcore/(?:[^\s'"` + "`" + `;|&)(<>]*\.py|\*)`; named.String() != want {
		t.Errorf("named = %s, want %s", named, want)
	}
	if want := `(?m)^(?:\./)?core/[A-Za-z0-9_]+\.py[:-]`; hit.String() != want {
		t.Errorf("hit = %s, want %s", hit, want)
	}
}
