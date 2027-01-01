// Package target loads a target definition: the product under test, as the
// runner needs to know it (ADR 0007). Everything product-specific lives in
// targets/<id>/target.yaml; the stager, the audit, verification, scoring
// and the prompt read it from there.
package target

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"
)

// Target is one directory under targets/.
type Target struct {
	ID   string `yaml:"id"`
	Name string `yaml:"name"` // what the adopter is told the product is called

	// Checkout is the product's directory name in the workspace; defaults
	// to the id.
	Checkout string `yaml:"checkout"`

	// Baseline is a job done the way it is done today, with no product in it
	// (ADR 0018): there is no checkout, and the commit in the record is this
	// repository's. Source.Dir is then an absolute path on the adopter's
	// machine that it must not read.
	Baseline bool `yaml:"baseline"`

	// Source is the code the adopter may run but never read.
	Source Source `yaml:"source"`

	Redact        []Redaction `yaml:"redact"`
	RedactionNote string      `yaml:"redaction_note"` // one sentence for the prompt; empty when nothing is redacted

	// AnswerKey names files of the target's own, relative to its directory,
	// that hold what the adopter must not see (surfactor-board: the estate
	// it is replayed against). The leak check reads its tokens from them as
	// well as from the company's bundle, and is not applicable only when
	// there are neither (issue #10, ADR 0010 amendment 2).
	AnswerKey []string `yaml:"answer_key"`

	StageTable      string  `yaml:"stage_table"`      // where the adopter finds the stage names
	RegistersMarker string  `yaml:"registers_marker"` // a file that marks the adopter's working directory under out/
	Stages          []Stage `yaml:"stages"`

	Preregistration *Preregistration `yaml:"preregistration"`

	// Instance is how to start the product on the adopter's own data, for
	// stages whose evidence is a running instance (ADR 0007 amendment 1).
	Instance *Instance `yaml:"instance"`

	// Release is the product as a self-hoster downloads it: assets of a
	// tagged release, staged beside the checkout (ADR 0009).
	Release *Release `yaml:"release"`

	// Keep, when set, is all of the checkout the adopter gets: what a reader
	// of the product's documentation has. For a product tested through its
	// own screens, whose source is in more languages than one Source rule
	// can name (ADR 0016).
	Keep []string `yaml:"keep"`

	// Build makes the program an adopter would download, for a version that
	// has no release yet (ADR 0016). Instead of Release, never with it.
	Build *Build `yaml:"build"`

	// Also are the other products in the test, when what is tested is
	// several working together (ADR 0016).
	Also []Product `yaml:"also"`

	// Prompt is the target's own wording for the three prompt lines that
	// differ between products: the network, where the adopter's work goes,
	// and when to stop.
	Prompt Prompt `yaml:"prompt"`

	// Container is the environment the container backend runs the adopter
	// in (ADR 0009); nil for a target that has none.
	Container *Container `yaml:"container"`

	// VM is the admin box the vm backend runs the adopter on (ADR 0011);
	// nil for a target that has none.
	VM *VM `yaml:"vm"`

	// Scorer is the command that scores the adopter's work, with
	// placeholders ({target}, {checkout}, {bundle}, {registers}, {out},
	// {workspace}, {repo}, {run}); empty for a target scored on stages alone.
	Scorer []string `yaml:"scorer"`

	Issues Issues `yaml:"issues"`

	// Dir is the directory the file was loaded from ({target} in Scorer).
	Dir string `yaml:"-"`
}

// Product is a further product under test beside the target's own: its
// checkout, reduced to Keep, and its program.
type Product struct {
	ID       string   `yaml:"id"` // names it on the command line and in the workspace
	Name     string   `yaml:"name"`
	Keep     []string `yaml:"keep"`
	Build    *Build   `yaml:"build"`
	IssuesTo string   `yaml:"issues_to"` // the repository its findings belong to
}

// Build is a command run in a clean worktree at the staged commit, on this
// host, and the program it leaves, copied to the workspace's downloads/.
type Build struct {
	Run    []string `yaml:"run"`
	Binary string   `yaml:"binary"` // relative to the worktree
	As     string   `yaml:"as"`     // its name in downloads/
}

func (b *Build) validate(where string) error {
	if b == nil {
		return nil
	}
	if len(b.Run) == 0 || !inside(b.Binary) || b.As == "" || strings.ContainsAny(b.As, `/\\`) {
		return fmt.Errorf("%s: run, a binary inside the checkout and a plain file name in as", where)
	}
	return nil
}

func inside(p string) bool {
	return p != "" && !filepath.IsAbs(p) && !strings.Contains(p, "..")
}

func validateKeep(where string, keep []string) error {
	for _, k := range keep {
		if !inside(k) {
			return fmt.Errorf("%s: %q is not a path inside the checkout", where, k)
		}
	}
	return nil
}

// Source is a directory of the checkout the adopter must not read, and the
// extension of the files in it that count as source ("" for any file).
// Dir "." is the whole checkout: every file with Ext, wherever it is, and
// then Ext is required (issue #11).
type Source struct {
	Dir string `yaml:"dir"`
	Ext string `yaml:"ext"`
}

// Redaction is a path removed from the adopter's checkout, with the reason.
type Redaction struct {
	Path   string `yaml:"path" json:"path"`
	Reason string `yaml:"reason" json:"reason"`
}

// Stage is one row of the target's setup path, with exactly one kind of
// evidence:
//
//	command     a shell command that did not fail and contains every string
//	files       every named file exists under the register directory and
//	            holds non-empty JSON
//	implied_by  reached when any of the named stages is
//	result      a result file the product wrote, optionally checked by
//	            fingerprint against the files beside it
//	instance    the target's checker, run against the product started on
//	            the adopter's own database after the run, says so
type Stage struct {
	Name      string   `yaml:"name"`
	Command   []string `yaml:"command"`
	Files     []string `yaml:"files"`
	ImpliedBy []string `yaml:"implied_by"`
	Result    *Result  `yaml:"result"`
	Instance  bool     `yaml:"instance"`
	Evidence  string   `yaml:"evidence"` // the record's evidence line for implied_by
}

// Result is a JSON file the product writes when its check has run. Passed
// is the boolean field carrying its verdict, if any.
type Result struct {
	File        string       `yaml:"file"`
	Passed      string       `yaml:"passed"`
	Fingerprint *Fingerprint `yaml:"fingerprint"`
}

// Fingerprint is sha256 over, for each file in order: its name, NUL, its
// bytes or "<absent>", NUL. Field is where the result file carries it.
type Fingerprint struct {
	Field string   `yaml:"field"`
	Files []string `yaml:"files"`
}

// Preregistration is a file the adopter must write before the product's
// check first runs and not rewrite after. Run is a regexp matching a
// command that runs the check.
type Preregistration struct {
	File string `yaml:"file"`
	Run  string `yaml:"run"`
}

// Instance starts the product after the run on a copy of the database the
// adopter's own instance wrote, and runs the target's checker against it.
// Its public API is the evidence: what the adopter actually used.
//
// Placeholders: {database} the copied database, {port} a free port, in
// Env; {target} this directory and {database}, in Sanitize; {target}, {url}
// the instance's base URL and {out} a directory of the run's that outlives
// the check (ADR 0010), in Check.
type Instance struct {
	Binary   string            `yaml:"binary"`   // the executable, relative to the checkout, or release:<asset> for the operator's cached copy
	Database string            `yaml:"database"` // the file name the adopter's instance created, found under the workspace
	Env      map[string]string `yaml:"env"`
	Ready    string            `yaml:"ready"` // a GET path that answers 200 once the instance is up
	// Container runs the instance in the target's adopter image behind its
	// gate, published on loopback only (ADR 0009), instead of on this host.
	// On this host it runs, with the checker, in a network namespace whose
	// only interface is loopback (ADR 0010 amendment 1).
	Container bool `yaml:"container"`
	// Sanitize, when set, runs on the copied database before the instance
	// starts, and the instance does not start unless it succeeds: it blanks
	// whatever on the board could reach outside the host (ADR 0010). The
	// adopter's own file is never touched.
	Sanitize []string `yaml:"sanitize"`
	// Check prints {"stages": {"<name>": {"reached": bool, "evidence": "...", "at": "<RFC 3339>"}}}
	// or {"error": "..."}.
	Check []string `yaml:"check"`
}

// Release names a GitHub release's assets. The stager downloads them once
// into the operator's cache, checks each against the release's own digest
// (refusing an asset the release publishes no digest for, or does not
// have), and copies them into <workspace>/<Dir>.
type Release struct {
	Repo   string   `yaml:"repo"`   // owner/name
	Assets []string `yaml:"assets"` // file names; {tag} is replaced by the tag
	Dir    string   `yaml:"dir"`    // workspace directory; default "downloads"
	Note   string   `yaml:"note"`   // one sentence for the prompt
}

// AssetNames are the asset file names at tag.
func (r Release) AssetNames(tag string) []string {
	out := make([]string, len(r.Assets))
	for i, a := range r.Assets {
		out[i] = strings.ReplaceAll(a, "{tag}", tag)
	}
	return out
}

// Prompt holds the target's wording; {out} is the adopter's out/ path.
type Prompt struct {
	Network string `yaml:"network"`
	Work    string `yaml:"work"`
	Stop    string `yaml:"stop"`
	// Outside, when set, names what beyond the workspace is the adopter's
	// as well (code-pantry: the drives and where the pantry is kept), and
	// lets it reach GitHub for the product's own use, while it still files
	// nothing there (ADR 0012). Empty: nothing outside the workspace, and
	// no GitHub, as before.
	Outside string `yaml:"outside"`
	// OutsideRoots are the absolute paths on the adopter's machine that
	// Outside makes its own, so the audit does not count them as escapes.
	// Paths under this repo, supaverse and the target's checkout still are
	// (ADR 0012 amendment 1). Only with Outside.
	OutsideRoots []string `yaml:"outside_roots"`
}

// Container is the container backend's environment: an image built from
// Build (a directory under the target), the network it joins, the resolver
// it uses, and Gate, a script run with NET_ADMIN in the container's network
// namespace before the adopter starts, which the adopter cannot undo.
type Container struct {
	Build     string   `yaml:"build"`
	Image     string   `yaml:"image"`
	Network   string   `yaml:"network"`
	DNS       []string `yaml:"dns"` // resolvers in order
	DNSSearch string   `yaml:"dns_search"`
	Gate      string   `yaml:"gate"`
}

// VM is the vm backend's admin box (ADR 0011): a Vagrantfile, provisioner,
// gate filter and gate proof in Dir, a NIC on the Docker network's bridge
// at Address (CIDR), and the resolvers it uses, in order.
type VM struct {
	Dir string `yaml:"dir"`
	// Network, Address, DNS and DNSSearch put a second NIC on a lab's Docker
	// bridge (surfactor). A target with no lab leaves them empty and the VM
	// has its management NIC only (ADR 0012).
	Network   string   `yaml:"network"`
	Address   string   `yaml:"address"`
	DNS       []string `yaml:"dns"`
	DNSSearch string   `yaml:"dns_search"`
	// Media are disks attached to the VM as removable drives (ADR 0012).
	Media []Medium `yaml:"media"`
	// Collect are file names the runner copies back from anywhere on the box
	// outside /work after the run, into <run>/vm/found/ (ADR 0011
	// amendment 1, generalised by ADR 0012).
	Collect []string `yaml:"collect"`
	// MediaKeep are file names copied back from every medium after the run,
	// with their paths on it; every medium's full listing is kept as well.
	MediaKeep []string `yaml:"media_keep"`
	// Prepare is a directory in Dir copied to the box after the workspace
	// and before the adopter. Its executable `run` is run as root with the
	// company's id, and then the directory is removed: what was on the
	// machine before the adopter sat down, such as a product already in use
	// (ADR 0016).
	Prepare string `yaml:"prepare"`
	// Probe is an executable in Dir that the runner runs as root on the box
	// after the adopter has finished, keeping what it prints in
	// <run>/vm/probe.json for the instance check (ADR 0014).
	Probe string `yaml:"probe"`
}

// Medium is one removable drive: a raw disk on the VM's USB (or SATA) bus,
// with one partition formatted as a shop-bought drive would be, mounted at
// /media/admin/<Label> as a desktop would mount it.
type Medium struct {
	ID    string `yaml:"id"`    // the runner's name for it: disk serial and evidence directory
	Label string `yaml:"label"` // the filesystem label, and its mount directory
	Size  string `yaml:"size"`  // qemu-img size: 512M, 2G
	FS    string `yaml:"fs"`    // vfat | exfat | ext4
	Bus   string `yaml:"bus"`   // usb (default) | sata
	// UnplugWhen, when set, is a path on the medium: once the adopter has
	// put a file there, the runner pulls the drive out of the PC mid-run,
	// as someone takes a stick that is ready (ADR 0012 amendment 2). It is
	// plugged back in after the run, only so its evidence can be copied.
	UnplugWhen string `yaml:"unplug_when"`
}

// Issues says where the runner files the adopter's drafts.
type Issues struct {
	Repo  string `yaml:"repo"`
	Label string `yaml:"label"`
}

var (
	idRe   = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)
	nameRe = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
	repoRe = regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$`)
)

// Load reads targets/<id>/target.yaml.
func Load(path string) (Target, error) {
	var t Target
	f, err := os.Open(path)
	if err != nil {
		return t, err
	}
	defer f.Close()
	dec := yaml.NewDecoder(f)
	dec.KnownFields(true)
	if err := dec.Decode(&t); err != nil {
		return t, fmt.Errorf("%s: %w", path, err)
	}
	t.Dir = filepath.Dir(path)
	if abs, err := filepath.Abs(t.Dir); err == nil {
		t.Dir = abs
	}
	if t.Checkout == "" {
		t.Checkout = t.ID
	}
	if err := t.validate(filepath.Base(filepath.Dir(path))); err != nil {
		return t, fmt.Errorf("%s: %w", path, err)
	}
	return t, nil
}

// LoadID loads targets/<id>/target.yaml under root.
func LoadID(root, id string) (Target, error) {
	return Load(filepath.Join(root, "targets", id, "target.yaml"))
}

func (t Target) validate(dir string) error {
	if !idRe.MatchString(t.ID) {
		return fmt.Errorf("id %q: lower-case letters, digits and hyphens", t.ID)
	}
	if t.ID != dir {
		return fmt.Errorf("id %q does not match directory %q", t.ID, dir)
	}
	if strings.TrimSpace(t.Name) == "" {
		return fmt.Errorf("missing name")
	}
	if strings.ContainsAny(t.Checkout, `/\`) || t.Checkout == "company" || t.Checkout == "out" {
		return fmt.Errorf("checkout %q: one directory name, not company or out", t.Checkout)
	}
	if t.Baseline {
		if err := t.validateBaseline(); err != nil {
			return err
		}
	} else if t.Source.Dir == "" || filepath.IsAbs(t.Source.Dir) || strings.Contains(t.Source.Dir, "..") {
		return fmt.Errorf("source.dir: a path inside the checkout")
	}
	if filepath.Clean(t.Source.Dir) == "." && t.Source.Ext == "" {
		return fmt.Errorf("source: dir \".\" (the whole checkout) needs an ext")
	}
	for _, k := range t.AnswerKey {
		if k == "" || filepath.IsAbs(k) || strings.Contains(k, "..") {
			return fmt.Errorf("answer_key: %q is not a path inside the target's directory", k)
		}
		if t.Dir != "" {
			if _, err := os.Stat(filepath.Join(t.Dir, k)); err != nil {
				return fmt.Errorf("answer_key: %v", err)
			}
		}
	}
	for _, r := range t.Redact {
		if r.Path == "" || r.Reason == "" || filepath.IsAbs(r.Path) || strings.Contains(r.Path, "..") {
			return fmt.Errorf("redact: each entry needs a path inside the checkout and a reason")
		}
	}
	if len(t.Redact) > 0 && strings.TrimSpace(t.RedactionNote) == "" {
		return fmt.Errorf("redaction_note: say what the adopter's checkout omits")
	}
	if err := validateKeep("keep", t.Keep); err != nil {
		return err
	}
	if err := t.Build.validate("build"); err != nil {
		return err
	}
	if t.Build != nil && t.Release != nil {
		return fmt.Errorf("build and release: one or the other")
	}
	names := map[string]bool{t.Checkout: true, "company": true, "out": true, "downloads": true}
	for _, a := range t.Also {
		if !idRe.MatchString(a.ID) || names[a.ID] {
			return fmt.Errorf("also: id %q must be unique lower-case letters, digits and hyphens, and not another directory of the workspace", a.ID)
		}
		names[a.ID] = true
		// Whole checkouts are refused here: the source rule is the target's
		// own, so nothing would watch this one.
		if a.Name == "" || len(a.Keep) == 0 {
			return fmt.Errorf("also %s: needs a name and keep", a.ID)
		}
		if err := validateKeep("also "+a.ID+": keep", a.Keep); err != nil {
			return err
		}
		if err := a.Build.validate("also " + a.ID + ": build"); err != nil {
			return err
		}
	}
	if strings.TrimSpace(t.StageTable) == "" {
		return fmt.Errorf("missing stage_table")
	}
	if len(t.Stages) == 0 {
		return fmt.Errorf("no stages")
	}
	seen := map[string]bool{}
	for i, s := range t.Stages {
		if !nameRe.MatchString(s.Name) || seen[s.Name] {
			return fmt.Errorf("stage %d: name %q must be unique snake_case", i, s.Name)
		}
		seen[s.Name] = true
		kinds := 0
		for _, set := range []bool{len(s.Command) > 0, len(s.Files) > 0, len(s.ImpliedBy) > 0, s.Result != nil, s.Instance} {
			if set {
				kinds++
			}
		}
		if kinds != 1 {
			return fmt.Errorf("stage %s: exactly one of command, files, implied_by, result, instance", s.Name)
		}
		if s.Instance && t.Instance == nil {
			return fmt.Errorf("stage %s: instance evidence needs an instance block", s.Name)
		}
		if (len(s.Files) > 0 || s.Result != nil) && t.RegistersMarker == "" {
			return fmt.Errorf("stage %s: files and result evidence need registers_marker", s.Name)
		}
		if s.Result != nil && s.Result.File == "" {
			return fmt.Errorf("stage %s: result.file", s.Name)
		}
		if fp := s.Result; fp != nil && fp.Fingerprint != nil && (fp.Fingerprint.Field == "" || len(fp.Fingerprint.Files) == 0) {
			return fmt.Errorf("stage %s: fingerprint needs field and files", s.Name)
		}
	}
	for _, s := range t.Stages {
		for _, n := range s.ImpliedBy {
			if !seen[n] {
				return fmt.Errorf("stage %s: implied_by names unknown stage %q", s.Name, n)
			}
		}
	}
	if p := t.Preregistration; p != nil {
		if p.File == "" || p.Run == "" {
			return fmt.Errorf("preregistration needs file and run")
		}
		if _, err := regexp.Compile(p.Run); err != nil {
			return fmt.Errorf("preregistration.run: %w", err)
		}
	}
	if in := t.Instance; in != nil && in.Binary == "" {
		// A check without a product: the checker reads the adopter's
		// artefacts itself (ADR 0012).
		if len(in.Check) == 0 || in.Database != "" || in.Ready != "" || in.Container || len(in.Sanitize) > 0 {
			return fmt.Errorf("instance without binary takes check only")
		}
	} else if in != nil {
		if filepath.IsAbs(in.Binary) || strings.Contains(in.Binary, "..") {
			return fmt.Errorf("instance.binary: a path inside the checkout, or release:<asset>")
		}
		if in.Database == "" || strings.ContainsAny(in.Database, `/\`) {
			return fmt.Errorf("instance.database: a file name")
		}
		if !strings.HasPrefix(in.Ready, "/") || len(in.Check) == 0 {
			return fmt.Errorf("instance needs ready (a path) and check")
		}
		if in.Container && t.Container == nil {
			return fmt.Errorf("instance.container needs a container block")
		}
	}
	if strings.TrimSpace(t.Prompt.Network) == "" || strings.TrimSpace(t.Prompt.Work) == "" || strings.TrimSpace(t.Prompt.Stop) == "" {
		return fmt.Errorf("prompt needs network, work and stop")
	}
	if len(t.Prompt.OutsideRoots) > 0 && t.Prompt.Outside == "" {
		return fmt.Errorf("prompt.outside_roots needs prompt.outside, which tells the adopter they are its own")
	}
	for _, r := range t.Prompt.OutsideRoots {
		if !filepath.IsAbs(r) || filepath.Clean(r) != r {
			return fmt.Errorf("prompt.outside_roots: %q is not a clean absolute path", r)
		}
	}
	if r := t.Release; r != nil {
		if !repoRe.MatchString(r.Repo) || len(r.Assets) == 0 {
			return fmt.Errorf("release needs repo (owner/name) and assets")
		}
		for _, a := range r.Assets {
			if a == "" || strings.ContainsAny(a, `/\`) {
				return fmt.Errorf("release.assets: file names")
			}
		}
		if r.Dir == "" {
			t.Release.Dir = "downloads"
		} else if strings.ContainsAny(r.Dir, `/\`) || r.Dir == t.Checkout || r.Dir == "company" || r.Dir == "out" {
			return fmt.Errorf("release.dir %q: one directory name, not the checkout, company or out", r.Dir)
		}
	}
	if in := t.Instance; in != nil && strings.HasPrefix(in.Binary, "release:") {
		name := strings.TrimPrefix(in.Binary, "release:")
		if t.Release == nil || !contains(t.Release.Assets, name) {
			return fmt.Errorf("instance.binary %q names no release asset", in.Binary)
		}
	}
	if c := t.Container; c != nil {
		if c.Build == "" || c.Image == "" || c.Network == "" || c.Gate == "" {
			return fmt.Errorf("container needs build, image, network and gate")
		}
		for _, p := range []string{c.Build, c.Gate} {
			if filepath.IsAbs(p) || strings.Contains(p, "..") {
				return fmt.Errorf("container: %q must be inside the target directory", p)
			}
		}
	}
	if v := t.VM; v != nil {
		if v.Dir == "" {
			return fmt.Errorf("vm needs dir")
		}
		if filepath.IsAbs(v.Dir) || strings.Contains(v.Dir, "..") {
			return fmt.Errorf("vm: %q must be inside the target directory", v.Dir)
		}
		if (v.Network == "") != (v.Address == "") {
			return fmt.Errorf("vm: network and address go together (a lab NIC), or neither")
		}
		if v.Address != "" {
			if _, _, err := net.ParseCIDR(v.Address); err != nil {
				return fmt.Errorf("vm.address: %w", err)
			}
		}
		if v.Probe != "" {
			if v.Probe != filepath.Base(v.Probe) || v.Probe == "." || v.Probe == ".." {
				return fmt.Errorf("vm.probe: %q is not a file name in vm.dir", v.Probe)
			}
			if t.Dir != "" {
				if _, err := os.Stat(filepath.Join(t.Dir, v.Dir, v.Probe)); err != nil {
					return fmt.Errorf("vm.probe: %v", err)
				}
			}
		}
		ids, labels := map[string]bool{}, map[string]bool{}
		for i, m := range v.Media {
			if !mediumIDRe.MatchString(m.ID) || ids[m.ID] {
				return fmt.Errorf("vm.media[%d]: id %q: lowercase letters, digits and -, unique", i, m.ID)
			}
			if !labelRe.MatchString(m.Label) || labels[m.Label] {
				return fmt.Errorf("vm.media[%d]: label %q: letters, digits, - and _, at most 11, unique", i, m.Label)
			}
			if !sizeRe.MatchString(m.Size) {
				return fmt.Errorf("vm.media[%d]: size %q: a number and M or G", i, m.Size)
			}
			switch m.FS {
			case "vfat", "exfat", "ext4":
			default:
				return fmt.Errorf("vm.media[%d]: fs %q: vfat, exfat or ext4", i, m.FS)
			}
			switch m.Bus {
			case "":
				v.Media[i].Bus = "usb"
			case "usb", "sata":
			default:
				return fmt.Errorf("vm.media[%d]: bus %q: usb or sata", i, m.Bus)
			}
			if u := m.UnplugWhen; u != "" && (filepath.IsAbs(u) || filepath.Clean(u) != u || u == "." || strings.HasPrefix(u, "..") || strings.ContainsAny(u, "'\"`$\\")) {
				return fmt.Errorf("vm.media[%d]: unplug_when %q: a clean relative path on the medium", i, u)
			}
			ids[m.ID], labels[m.Label] = true, true
		}
		for _, n := range append(append([]string{}, v.Collect...), v.MediaKeep...) {
			if n == "" || strings.ContainsAny(n, "/\\*?[ '\"") {
				return fmt.Errorf("vm: collect and media_keep take plain file names, not %q", n)
			}
		}
	}
	if t.Baseline {
		return nil // nobody's product, so nowhere to file
	}
	if !repoRe.MatchString(t.Issues.Repo) || t.Issues.Label == "" {
		return fmt.Errorf("issues needs repo (owner/name) and label")
	}
	return nil
}

// validateBaseline refuses whatever only makes sense with a product.
func (t Target) validateBaseline() error {
	if !filepath.IsAbs(t.Source.Dir) || filepath.Clean(t.Source.Dir) != t.Source.Dir || t.Source.Dir == "/" || t.Source.Ext != "" {
		return fmt.Errorf("baseline: source.dir is the clean absolute path on the adopter's machine it must not read, and takes no ext")
	}
	if t.Checkout != t.ID || len(t.Keep) > 0 || len(t.Redact) > 0 || t.Build != nil || t.Release != nil || len(t.Also) > 0 || t.RegistersMarker != "" || t.Preregistration != nil || t.Issues != (Issues{}) {
		return fmt.Errorf("baseline: no product, so no checkout, keep, redact, build, release, also, registers_marker, preregistration or issues")
	}
	if t.Instance != nil && t.Instance.Binary != "" {
		return fmt.Errorf("baseline: instance takes check only")
	}
	if t.VM == nil {
		return fmt.Errorf("baseline: runs on a vm, which keeps the desk's own files out of reach")
	}
	return nil
}

// WithCompany fills {company}, the company's directory, in the commands that
// judge a run: its answers are read there, on the operator's machine.
func (t Target) WithCompany(dir string) Target {
	fill := func(in []string) []string {
		out := make([]string, len(in))
		for i, a := range in {
			out[i] = strings.ReplaceAll(a, "{company}", dir)
		}
		return out
	}
	if len(t.Scorer) > 0 {
		t.Scorer = fill(t.Scorer)
	}
	if t.Instance != nil {
		in := *t.Instance
		in.Check = fill(in.Check)
		t.Instance = &in
	}
	return t
}

var (
	mediumIDRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,15}$`)
	labelRe    = regexp.MustCompile(`^[A-Za-z0-9_-]{1,11}$`)
	sizeRe     = regexp.MustCompile(`^[1-9][0-9]{0,4}[MG]$`)
)

// Names are the stage names in order.
func (t Target) Names() []string {
	n := make([]string, len(t.Stages))
	for i, s := range t.Stages {
		n[i] = s.Name
	}
	return n
}

// Index returns a stage's position, or -1.
func (t Target) Index(name string) int {
	for i, s := range t.Stages {
		if s.Name == name {
			return i
		}
	}
	return -1
}

// Compute returns the fingerprint of dir.
func (f Fingerprint) Compute(dir string) string {
	h := sha256.New()
	for _, name := range f.Files {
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

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// ScorerArgs fills the scorer's placeholders. {run} (the run directory) is
// filled by score.Run. {workspace} is the staged
// workspace and {repo} the operator's checkout the run was staged from;
// ScorerArgs leaves them for ScorerArgsWith.
func (t Target) ScorerArgs(checkout, bundle, registers, out string) []string {
	return t.ScorerArgsWith(checkout, bundle, registers, out, "{workspace}", "{repo}")
}

// ScorerArgsWith fills every placeholder.
func (t Target) ScorerArgsWith(checkout, bundle, registers, out, workspace, repo string) []string {
	r := strings.NewReplacer("{target}", t.Dir, "{checkout}", checkout, "{bundle}", bundle, "{registers}", registers, "{out}", out, "{workspace}", workspace, "{repo}", repo)
	args := make([]string, len(t.Scorer))
	for i, a := range t.Scorer {
		args[i] = r.Replace(a)
	}
	return args
}
