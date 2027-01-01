package target

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadBlastRadius(t *testing.T) {
	tg, err := Load("../targets/blast-radius/target.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if tg.Checkout != "blast-radius" || tg.Source.Dir != "core" || len(tg.Stages) != 9 {
		t.Errorf("checkout=%q source=%+v stages=%d", tg.Checkout, tg.Source, len(tg.Stages))
	}
	if tg.Index("backtest_run") != 8 || tg.Index("nope") != -1 {
		t.Errorf("index wrong")
	}
	args := tg.ScorerArgs("/c", "/b", "/r", "/o")
	if !strings.HasSuffix(args[2], "/targets/blast-radius/score.py") || args[3] != "/c" || args[6] != "/o" {
		t.Errorf("scorer args = %v", args)
	}
}

func TestLoadRejects(t *testing.T) {
	base := `id: x
name: x
source: {dir: src}
stage_table: the table
issues: {repo: o/x, label: fieldtest}
prompt: {network: n, work: w, stop: s}
`
	for name, body := range map[string]string{
		"no stages":            base,
		"two kinds":            base + "registers_marker: a.json\nstages:\n  - {name: a, command: [x], files: [a.json]}\n",
		"files, no mark":       base + "stages:\n  - {name: a, files: [a.json]}\n",
		"bad implied":          base + "stages:\n  - {name: a, implied_by: [b]}\n",
		"unknown field":        base + "stages:\n  - {name: a, command: [x]}\nextra: 1\n",
		"redact no note":       base + "redact: [{path: p, reason: r}]\nstages:\n  - {name: a, command: [x]}\n",
		"no prompt":            strings.Replace(base, "prompt: {network: n, work: w, stop: s}\n", "", 1) + "stages:\n  - {name: a, command: [x]}\n",
		"release no tag asset": base + "release: {repo: o/x, assets: [a/b]}\nstages:\n  - {name: a, command: [x]}\n",
		"binary no asset":      base + "release: {repo: o/x, assets: [app]}\ninstance: {binary: \"release:other\", database: x.db, ready: /v, check: [x]}\nstages:\n  - {name: a, instance: true}\n",
		"container no gate":    base + "container: {build: adopter, image: i, network: n}\nstages:\n  - {name: a, command: [x]}\n",
		"root source no ext":   strings.Replace(base, "source: {dir: src}", "source: {dir: .}", 1) + "stages:\n  - {name: a, command: [x]}\n",
		"answer key outside":   base + "answer_key: [../key.json]\nstages:\n  - {name: a, command: [x]}\n",
		"answer key missing":   base + "answer_key: [key.json]\nstages:\n  - {name: a, command: [x]}\n",
	} {
		dir := filepath.Join(t.TempDir(), "x")
		os.MkdirAll(dir, 0o755)
		p := filepath.Join(dir, "target.yaml")
		os.WriteFile(p, []byte(body), 0o644)
		if _, err := Load(p); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	dir := filepath.Join(t.TempDir(), "x")
	os.MkdirAll(dir, 0o755)
	p := filepath.Join(dir, "target.yaml")
	os.WriteFile(p, []byte(base+"stages:\n  - {name: a, command: [x]}\n"), 0o644)
	tg, err := Load(p)
	if err != nil {
		t.Fatalf("minimal target rejected: %v", err)
	}
	if tg.Checkout != "x" || len(tg.Scorer) != 0 {
		t.Errorf("defaults: %+v", tg)
	}
}

// An instance stage needs an instance block, and the block needs a binary
// inside the checkout, a database file name, a ready path and a check.
func TestInstanceValidation(t *testing.T) {
	tg := Target{ID: "x", Name: "x", Checkout: "x", Source: Source{Dir: "pkg"}, StageTable: "the list",
		Stages: []Stage{{Name: "answers", Instance: true}}, Issues: Issues{Repo: "o/x", Label: "fieldtest"},
		Prompt: Prompt{Network: "n", Work: "w", Stop: "s"}}
	if err := tg.validate("x"); err == nil {
		t.Error("instance stage without an instance block accepted")
	}
	tg.Instance = &Instance{Binary: "bin/x", Database: "x.db", Ready: "/api/version", Check: []string{"true"}}
	if err := tg.validate("x"); err != nil {
		t.Error(err)
	}
	tg.Instance.Binary = "../x"
	if err := tg.validate("x"); err == nil {
		t.Error("binary outside the checkout accepted")
	}
}

// A release target names its assets; an instance may run one of them, and
// the release directory defaults to downloads.
func TestRelease(t *testing.T) {
	tg := Target{ID: "x", Name: "x", Checkout: "x", Source: Source{Dir: "pkg"}, StageTable: "the list",
		Stages: []Stage{{Name: "answers", Instance: true}}, Issues: Issues{Repo: "o/x", Label: "fieldtest"},
		Prompt:   Prompt{Network: "n", Work: "w", Stop: "s"},
		Release:  &Release{Repo: "o/x", Assets: []string{"app-linux", "extras-{tag}.zip"}},
		Instance: &Instance{Binary: "release:app-linux", Database: "x.db", Ready: "/v", Check: []string{"x"}}}
	if err := tg.validate("x"); err != nil {
		t.Fatal(err)
	}
	if tg.Release.Dir != "downloads" {
		t.Errorf("dir = %q", tg.Release.Dir)
	}
	if n := tg.Release.AssetNames("v1.2.0"); n[1] != "extras-v1.2.0.zip" {
		t.Errorf("names = %v", n)
	}
}

func TestLoadSurfactor(t *testing.T) {
	tg, err := Load("../targets/surfactor/target.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if tg.Release == nil || tg.Release.Dir != "downloads" || tg.Container == nil || !tg.Instance.Container {
		t.Errorf("release=%+v container=%+v", tg.Release, tg.Container)
	}
	if tg.Index("board_started") != 0 || tg.Index("writes_protected") != 5 {
		t.Errorf("stages = %v", tg.Names())
	}
}

// The light route (ADR 0010): the same product checked out, no container,
// a sanitised local instance whose check writes to {out}.
func TestLoadSurfactorBoard(t *testing.T) {
	tg, err := Load("../targets/surfactor-board/target.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if tg.Checkout != "surfactor" || tg.Container != nil || tg.Instance.Container || len(tg.Instance.Sanitize) == 0 {
		t.Errorf("checkout=%q container=%+v instance=%+v", tg.Checkout, tg.Container, tg.Instance)
	}
	if tg.Index("paths_complete") != 4 || tg.Index("writes_protected") != 6 || tg.Index("reporter_reported") != -1 {
		t.Errorf("stages = %v", tg.Names())
	}
	if len(tg.AnswerKey) != 1 || tg.AnswerKey[0] != "estate.json" {
		t.Errorf("answer_key = %v, want the estate (issue #10)", tg.AnswerKey)
	}
	if tg.VM == nil || tg.VM.Network != "" {
		t.Errorf("vm = %+v, want one with no lab NIC (ADR 0010 amendment 3)", tg.VM)
	}
}

// A vm with no lab NIC, media and no product binary (ADR 0012).
func TestVMMediaValidation(t *testing.T) {
	base := func() Target {
		return Target{
			ID: "x", Name: "x", Source: Source{Dir: "src"}, StageTable: "t",
			Stages:   []Stage{{Name: "a", Instance: true}},
			Prompt:   Prompt{Network: "n", Work: "w", Stop: "s"},
			Issues:   Issues{Repo: "o/r", Label: "l"},
			Instance: &Instance{Check: []string{"c"}},
			VM: &VM{Dir: "vm", Media: []Medium{{ID: "kit-1", Label: "FIELDKIT1", Size: "1G", FS: "vfat"}},
				Collect: []string{"ledger.db"}, MediaKeep: []string{".code-pantry-target"}},
		}
	}
	tg := base()
	if err := tg.validate("x"); err != nil {
		t.Fatal(err)
	}
	ok := base()
	ok.VM.Media[0].UnplugWhen = "manifests/index.html"
	ok.Prompt.Outside, ok.Prompt.OutsideRoots = "o", []string{"/"}
	if err := ok.validate("x"); err != nil {
		t.Errorf("unplug_when and outside_roots: %v", err)
	}
	if tg.VM.Media[0].Bus != "usb" {
		t.Errorf("bus defaults to usb, got %q", tg.VM.Media[0].Bus)
	}
	for name, mut := range map[string]func(*Target){
		"network without address": func(t *Target) { t.VM.Network = "labnet" },
		"duplicate label": func(t *Target) {
			t.VM.Media = append(t.VM.Media, Medium{ID: "kit-2", Label: "FIELDKIT1", Size: "1G", FS: "vfat"})
		},
		"label too long":        func(t *Target) { t.VM.Media[0].Label = "FIELDKIT0001" },
		"bad fs":                func(t *Target) { t.VM.Media[0].FS = "ntfs" },
		"bad size":              func(t *Target) { t.VM.Media[0].Size = "1T" },
		"bad bus":               func(t *Target) { t.VM.Media[0].Bus = "scsi" },
		"path in collect":       func(t *Target) { t.VM.Collect = []string{"../etc/passwd"} },
		"glob in keep":          func(t *Target) { t.VM.MediaKeep = []string{"*.yaml"} },
		"binaryless with ready": func(t *Target) { t.Instance.Ready = "/x" },
		"unplug absolute":       func(t *Target) { t.VM.Media[0].UnplugWhen = "/manifests/index.html" },
		"unplug escapes":        func(t *Target) { t.VM.Media[0].UnplugWhen = "../x" },
		"unplug quote":          func(t *Target) { t.VM.Media[0].UnplugWhen = "a'b" },
		"probe is a path":       func(t *Target) { t.VM.Probe = "../probe.py" },
		"outside_roots alone":   func(t *Target) { t.Prompt.OutsideRoots = []string{"/srv"} },
		"outside_roots relative": func(t *Target) {
			t.Prompt.Outside, t.Prompt.OutsideRoots = "o", []string{"srv"}
		},
	} {
		tg := base()
		mut(&tg)
		if err := tg.validate("x"); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

// A probe on the box in place of a product to start (ADR 0014).
func TestJatUtilTarget(t *testing.T) {
	tg, err := Load("../targets/jat-util/target.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if tg.VM == nil || tg.VM.Probe != "probe.py" || tg.VM.Network != "" || len(tg.VM.Media) != 0 || tg.Instance.Binary != "" {
		t.Errorf("vm=%+v instance=%+v", tg.VM, tg.Instance)
	}
	if tg.Index("jat_installed") != 0 || tg.Index("starter_tools") != 7 {
		t.Errorf("stages = %v", tg.Names())
	}
	rel, err := Load("../targets/jat-util-release/target.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if rel.Checkout != "jat-util" || rel.VM == nil || rel.VM.Probe == "" || rel.Index("published") != 6 {
		t.Errorf("checkout=%q vm=%+v stages=%v", rel.Checkout, rel.VM, rel.Names())
	}
	tg.VM.Probe = "absent.py"
	if err := tg.validate("jat-util"); err == nil {
		t.Error("a probe that is not in vm.dir was accepted")
	}
}

func TestUberventITAppTarget(t *testing.T) {
	tg, err := Load("../targets/ubervent-itapp/target.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if len(tg.Also) != 1 || tg.Also[0].ID != "ubervent" || tg.Build == nil || tg.Also[0].Build == nil || len(tg.Keep) == 0 {
		t.Errorf("want two built products reduced to their documentation: %+v", tg)
	}
	for _, f := range []string{"prepare/run", "probe.py", "provision.sh", "prove.sh", "gate.xml", "Vagrantfile"} {
		if _, err := os.Stat(filepath.Join(tg.Dir, tg.VM.Dir, f)); err != nil {
			t.Error(err)
		}
	}
	for name, breakIt := range map[string]func(*Target){
		"whole checkout of the other": func(t *Target) { t.Also[0].Keep = nil },
		"same directory as the first": func(t *Target) { t.Also[0].ID = "itapp" },
		"kept path outside":           func(t *Target) { t.Keep = []string{"../x"} },
		"build and release":           func(t *Target) { t.Release = &Release{Repo: "a/b", Assets: []string{"x"}} },
	} {
		bad, _ := Load("../targets/ubervent-itapp/target.yaml")
		breakIt(&bad)
		if err := bad.validate("ubervent-itapp"); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

// A job with no product in it (ADR 0018): no checkout and nowhere to file, and
// nothing that only makes sense with a product.
func TestBaseline(t *testing.T) {
	tg, err := Load("../targets/bas-by-hand/target.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if !tg.Baseline || tg.Source.Dir != "/var/lib/desk" {
		t.Fatalf("%+v", tg)
	}
	filled := tg.WithCompany("/c")
	if got := filled.Scorer[len(filled.Scorer)-1]; got != "/c/key" {
		t.Errorf("scorer's key: %q", got)
	}
	if got := tg.Scorer[len(tg.Scorer)-1]; got != "{company}/key" {
		t.Errorf("the target itself was changed: %q", got)
	}
	for name, change := range map[string]func(*Target){
		"relative source":   func(t *Target) { t.Source.Dir = "src" },
		"whole machine":     func(t *Target) { t.Source.Dir = "/" },
		"keep":              func(t *Target) { t.Keep = []string{"README.md"} },
		"build":             func(t *Target) { t.Build = &Build{Run: []string{"make"}, Binary: "x", As: "x"} },
		"issues":            func(t *Target) { t.Issues = Issues{Repo: "o/x", Label: "l"} },
		"no vm":             func(t *Target) { t.VM = nil },
		"a product started": func(t *Target) { in := *t.Instance; in.Binary = "x"; t.Instance = &in },
	} {
		bad := tg
		change(&bad)
		if bad.validate(bad.ID) == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
