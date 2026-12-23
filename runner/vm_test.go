package runner

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInterfacesWithFilter(t *testing.T) {
	dom := `<domain><devices>
    <interface type='network'>
      <mac address='52:54:00:3e:40:8a'/>
      <source network='vagrant-libvirt' bridge='virbr1'/>
      <model type='virtio'/>
      <driver iommu='off'/>
    </interface>
    <interface type='bridge'>
      <mac address='52:54:00:47:be:a1'/>
      <source bridge='br-9198e2a22459'/>
      <filterref filter='old'/>
    </interface>
</devices></domain>`
	got := Interfaces(dom)
	if len(got) != 2 {
		t.Fatalf("got %d interfaces", len(got))
	}
	a, b := WithFilter(got[0], "pt-gate-surfactor"), WithFilter(got[1], "pt-gate-surfactor")
	if !strings.Contains(a, "<driver iommu='off'/>") || !strings.Contains(a, "<filterref filter='pt-gate-surfactor'/>") {
		t.Errorf("management NIC:\n%s", a)
	}
	if strings.Contains(b, "'old'") || strings.Count(b, "<filterref") != 1 {
		t.Errorf("an existing filter was not replaced:\n%s", b)
	}
}

// The surfactor target's gate renders, names its filter, and refuses the
// lab gateway before it accepts the lab.
func TestRenderGateSurfactor(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "targets", "surfactor", "vm", "gate.xml"))
	if err != nil {
		t.Fatal(err)
	}
	x, err := RenderGate(raw, GateName("surfactor"))
	if err != nil {
		t.Fatal(err)
	}
	s := string(x)
	if strings.Contains(s, "{{") || !strings.Contains(s, "<filter name='pt-gate-surfactor'") {
		t.Fatalf("not rendered:\n%s", s)
	}
	gw, lab := strings.Index(s, "dstipaddr='172.28.0.1'"), strings.Index(s, "dstipaddr='172.28.0.0'")
	if gw < 0 || lab < 0 || gw > lab {
		t.Error("the gateway must be refused before the lab is accepted")
	}
	if _, err := RenderGate([]byte("<filter name='x'/>"), "y"); err == nil {
		t.Error("a gate without {{name}} rendered")
	}
}

func TestVagrantEnvDropsTheKey(t *testing.T) {
	env := vagrantEnv([]string{"PATH=/bin", "CLAUDE_CODE_OAUTH_TOKEN=s", "ANTHROPIC_API_KEY=k", "PT_VM_NAME=old"}, "PT_VM_NAME=new")
	j := strings.Join(env, "\n")
	if strings.Contains(j, "=s") || strings.Contains(j, "=k") || strings.Contains(j, "old") || !strings.Contains(j, "PT_VM_NAME=new") {
		t.Errorf("env: %v", env)
	}
}

func TestShellQuote(t *testing.T) {
	if got := shellQuote(`it's`); got != `'it'\''s'` {
		t.Errorf("%s", got)
	}
}

func TestWithUUID(t *testing.T) {
	def := []byte("<!-- c -->\n<filter name='g' chain='root'>\n  <rule/>\n</filter>\n")
	got := string(WithUUID(def, []byte("<filter name='g' chain='root'>\n  <uuid>1ed73c15-0fd3-412a-984c-bbacfd49a371</uuid>\n</filter>")))
	if !strings.Contains(got, "<filter name='g' chain='root'>\n  <uuid>1ed73c15-0fd3-412a-984c-bbacfd49a371</uuid>\n  <rule/>") {
		t.Errorf("got:\n%s", got)
	}
	if string(WithUUID(def, nil)) != string(def) {
		t.Error("no current filter changed the definition")
	}
}

// A run Claude Code refused (the operator's usage limit) says why, not
// "exited 1:" with nothing after it, as the first SRE vm run did.
func TestTranscriptWriterWhy(t *testing.T) {
	dir := t.TempDir()
	tw, err := newTranscriptWriter(dir, 0, func() {})
	if err != nil {
		t.Fatal(err)
	}
	tw.line([]byte(`{"type":"result","subtype":"success","is_error":true,"result":"You've hit your 5-hour limit","total_cost_usd":0}`))
	tw.close()
	if got := tw.why(filepath.Join(dir, "stderr.log")); got != "You've hit your 5-hour limit" {
		t.Errorf("why = %q", got)
	}
	ok, _ := newTranscriptWriter(t.TempDir(), 0, func() {})
	ok.line([]byte(`{"type":"result","is_error":false,"result":"done"}`))
	ok.close()
	if ok.failure != "" {
		t.Errorf("a successful result read as a failure: %q", ok.failure)
	}
}

// Only the throwaway VM's tester runs without permission checks.
func TestPermissionModes(t *testing.T) {
	arg := func(args []string) string {
		for i, a := range args {
			if a == "--permission-mode" && i+1 < len(args) {
				return args[i+1]
			}
		}
		return ""
	}
	if got := arg(claudeArgs(Options{}, bypassPermissions)); got != "bypassPermissions" {
		t.Errorf("mode = %q", got)
	}
	for f, want := range map[string]string{"vm.go": "bypassPermissions", "container.go": "acceptEdits", "local.go": "acceptEdits", "sprite.go": "acceptEdits"} {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(b), "claudeArgs(o, "+want+")") || !strings.Contains(string(b), "Permissions: "+want+",") {
			t.Errorf("%s does not run and record its tester with %s", f, want)
		}
	}
}
