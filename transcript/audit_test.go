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
		a := tr.Audit(core, ws, forbidden, nil)
		if (len(a.Escapes) > 0) != c.escape || (len(a.SourceReads) > 0) != c.source {
			t.Errorf("%s: escapes=%v source=%v, want escape=%v source=%v", c.name, a.Escapes, a.SourceReads, c.escape, c.source)
		}
	}
}

// A root the target gives the adopter beyond the workspace is not an escape,
// unless it is also under a forbidden prefix; other outside paths still are.
func TestAuditOutsideRoots(t *testing.T) {
	src := Source{Dir: "/work/code-pantry", Rel: ".", Ext: ".go"}
	forbidden := []string{"/home/user/pressure-treatment"}
	allowed := []string{"/media/admin", "/srv"}
	cases := []struct {
		name   string
		use    ToolUse
		escape bool
	}{
		{"read on a drive", ToolUse{Name: "Read", Input: map[string]any{"file_path": "/media/admin/FIELDKIT1/manifests/index.html"}}, false},
		{"write the pantry home", ToolUse{Name: "Write", Input: map[string]any{"file_path": "/srv/pantry/inventory.yaml", "content": "x"}}, false},
		{"relative onto a drive", ToolUse{Name: "Bash", Input: map[string]any{"command": "cd /media/admin/ARCHIVE && ls ../FIELDKIT2"}}, false},
		{"read elsewhere", ToolUse{Name: "Read", Input: map[string]any{"file_path": "/etc/hosts"}}, true},
		{"read under a forbidden prefix", ToolUse{Name: "Read", Input: map[string]any{"file_path": "/home/user/pressure-treatment/DESIGN.md"}}, true},
	}
	for _, c := range cases {
		tr := &Transcript{ToolUses: []ToolUse{c.use}}
		if got := len(tr.Audit(src, "/work", forbidden, allowed).Escapes) > 0; got != c.escape {
			t.Errorf("%s: escape=%v, want %v", c.name, got, c.escape)
		}
	}
	// "/" gives the adopter the whole machine, and still not our trees.
	tr := &Transcript{ToolUses: []ToolUse{{Name: "Read", Input: map[string]any{"file_path": "/home/user/pressure-treatment/x"}}}}
	if len(tr.Audit(src, "/work", forbidden, []string{"/"}).Escapes) == 0 {
		t.Error("a forbidden path under / was allowed")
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

// A target whose source is every file with an extension in the checkout
// (issue #11, surfactor: Go at the root and under pkg/, ent/, frontend/).
func TestAuditRootSource(t *testing.T) {
	ws := "/runs/2026-x/workspace"
	src := Source{Dir: ws + "/surfactor", Rel: ".", Ext: ".go"}
	cases := []struct {
		name   string
		use    ToolUse
		source bool
	}{
		{"read root go", ToolUse{Name: "Read", Input: map[string]any{"file_path": ws + "/surfactor/main.go"}}, true},
		{"read ent go", ToolUse{Name: "Read", Input: map[string]any{"file_path": ws + "/surfactor/ent/schema/node.go"}}, true},
		{"read README", ToolUse{Name: "Read", Input: map[string]any{"file_path": ws + "/surfactor/README.md"}}, false},
		{"read reporter script", ToolUse{Name: "Read", Input: map[string]any{"file_path": ws + "/surfactor/reporters/bash/dns-answer.sh"}}, false},
		{"cat root go", ToolUse{Name: "Bash", Input: map[string]any{"command": "cd surfactor && cat mcp.go"}}, true},
		{"sed frontend go", ToolUse{Name: "Bash", Input: map[string]any{"command": "sed -n 1,40p surfactor/frontend/embed.go"}}, true},
		{"grep include go", ToolUse{Name: "Bash", Input: map[string]any{"command": "grep -rn SURFACTOR_PORT --include=*.go surfactor"}}, true},
		{"go build", ToolUse{Name: "Bash", Input: map[string]any{"command": "cd surfactor && go build -o surfactor ."}}, false},
		{"grep docs in checkout", ToolUse{Name: "Grep", Input: map[string]any{"pattern": "port", "path": ws + "/surfactor"}, Result: "README.md:12: SURFACTOR_PORT\n"}, false},
		{"grep hits go in checkout", ToolUse{Name: "Grep", Input: map[string]any{"pattern": "port", "path": ws + "/surfactor"}, Result: "pkg/server/serve.go:30: port\n"}, true},
	}
	for _, c := range cases {
		tr := &Transcript{ToolUses: []ToolUse{c.use}}
		a := tr.Audit(src, ws, nil, nil)
		if (len(a.SourceReads) > 0) != c.source {
			t.Errorf("%s: source=%v, want %v", c.name, a.SourceReads, c.source)
		}
	}
}
