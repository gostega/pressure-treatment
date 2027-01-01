package runner

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/gostega/pressure-treatment/target"
)

// VM runs the adopter on a throwaway Debian VM (ADR 0011): brought up from
// the target's Vagrantfile with its Vagrant state under the run directory,
// a NIC on the target network's Docker bridge, and a libvirt network filter
// on every NIC as the gate. The host's libvirt enforces the filter, so the
// adopter, root on its own box with Docker, cannot change it. The gate is
// proved from inside before the workspace is copied in. Enforcement is
// "sandbox".
type VM struct {
	Spec      target.VM
	TargetID  string
	TargetDir string
	CompanyID string   // passed to the target's prepare step
	Behind    string   // the company's directory for the prepare step alone; "" for none
	Collect   []string // file names copied back from outside /work afterwards (an instance's database, a ledger)
}

func (VM) Name() string { return "vm" }

// VMUser is the adopter's account on the box (provision.sh makes it).
const VMUser = "admin"

const libvirtURI = "qemu:///system"

func (v VM) Run(ctx context.Context, o Options) (Result, error) {
	token, err := "", error(nil)
	if !o.Preflight {
		if token, err = oauthToken(); err != nil {
			return Result{}, err
		}
	}
	box, err := v.up(ctx, o)
	if box != nil && !o.Keep {
		defer func() {
			if err := box.destroy(); err != nil {
				fmt.Fprintf(os.Stderr, "pt: %v\n", err)
			}
		}()
	}
	if err != nil {
		return Result{Backend: v.Name()}, err
	}
	if err := box.gate(v); err != nil {
		return Result{Backend: v.Name()}, err
	}
	if err := box.attachMedia(v.Spec.Media); err != nil {
		return Result{Backend: v.Name()}, fmt.Errorf("media: %w", err)
	}
	if err := box.push(o.Workspace); err != nil {
		return Result{Backend: v.Name()}, fmt.Errorf("copy the workspace in: %w", err)
	}
	if err := box.prepare(v.Spec.Prepare, v.CompanyID, v.Behind); err != nil {
		return Result{Backend: v.Name()}, err
	}
	if o.Preflight {
		// Everything a run does but the adopter: the box, the gate and its
		// proof, the copy in and back. No key is needed and none is sent.
		var ver bytes.Buffer
		if err := box.ssh(VMUser, nil, &ver, "cd /work && claude --version && ls -A /work | head -50"); err != nil {
			return Result{Backend: v.Name()}, fmt.Errorf("preflight: claude on the box: %w", err)
		}
		fmt.Fprintf(box.log, "pt: preflight as %s:\n%s", VMUser, ver.String())
		if err := box.pull(o.Workspace); err != nil {
			return Result{Backend: v.Name()}, fmt.Errorf("preflight: copy the workspace back: %w", err)
		}
		box.collect(v.Collect)
		box.collectMedia(v.Spec.Media, v.Spec.MediaKeep)
		if err := box.probe(v.Spec.Probe); err != nil {
			return Result{Backend: v.Name()}, fmt.Errorf("preflight: %w", err)
		}
		fmt.Printf("preflight: the box came up, the gate held, the workspace went in and came back, and claude answered:\n%s", ver.String())
		return Result{Backend: v.Name(), Stopped: "preflight"}, nil
	}
	keyName, keyValue := "CLAUDE_CODE_OAUTH_TOKEN", token
	if token == "" {
		keyName, keyValue = "ANTHROPIC_API_KEY", os.Getenv("ANTHROPIC_API_KEY")
	}
	// On SSH's stdin into a 0600 file; read into the environment and
	// removed before claude starts. Never on argv, here or there.
	if err := box.ssh(VMUser, strings.NewReader(keyValue), nil, `umask 077; cat > "$HOME/.pt-key"`); err != nil {
		return Result{Backend: v.Name()}, fmt.Errorf("pass the key: %w", err)
	}
	wctx, stopWatch := context.WithCancel(ctx)
	pulled := box.watchUnplug(wctx, v.Spec.Media, 15*time.Second)
	res, runErr := box.claude(ctx, o, keyName)
	stopWatch()
	box.replug(<-pulled)
	if err := box.pull(o.Workspace); err != nil && runErr == nil {
		runErr = fmt.Errorf("copy the workspace back: %w", err)
	}
	box.collect(v.Collect)
	box.collectMedia(v.Spec.Media, v.Spec.MediaKeep)
	if err := box.probe(v.Spec.Probe); err != nil && runErr == nil {
		runErr = err
	}
	if runErr != nil {
		return res, runErr
	}
	return res, writeResult(o.RunDir, res)
}

// box is one run's VM.
type box struct {
	name   string // the libvirt domain and Vagrant machine name
	dir    string // <run>/vm
	vmDir  string // the target's Vagrantfile directory
	env    []string
	sshCfg string
	log    *os.File
	vols   []string        // libvirt volumes made for media, removed with the box
	disks  map[string]disk // how each medium is attached, by id
	free   func()          // gives the lab's address back; nil without a lab
}

func vmName(runDir string) string { return containerName(runDir) }

// up brings the VM up and writes its SSH config. A non-nil box is returned
// as soon as Vagrant may have created something, so the caller destroys it.
func (v VM) up(ctx context.Context, o Options) (*box, error) {
	bridge := ""
	if v.Spec.Network != "" {
		var err error
		if bridge, err = DockerBridge(v.Spec.Network); err != nil {
			return nil, err
		}
	}
	dir := filepath.Join(o.RunDir, "vm")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	log, err := os.Create(filepath.Join(dir, "vm.log"))
	if err != nil {
		return nil, err
	}
	b := &box{name: vmName(o.RunDir), dir: dir, vmDir: filepath.Join(v.TargetDir, v.Spec.Dir), log: log}
	b.env = vagrantEnv(os.Environ(),
		"VAGRANT_DOTFILE_PATH="+filepath.Join(dir, ".vagrant"),
		"PT_VM_NAME="+b.name,
		"PT_VM_BRIDGE="+bridge,
		"PT_VM_ADDRESS="+v.Spec.Address,
		"PT_VM_DNS="+strings.Join(v.Spec.DNS, " "),
		"PT_VM_SEARCH="+v.Spec.DNSSearch,
	)
	if bridge != "" {
		fmt.Fprintf(log, "pt: vm %s on %s (%s) at %s\n", b.name, v.Spec.Network, bridge, v.Spec.Address)
	} else {
		fmt.Fprintf(log, "pt: vm %s, no lab network\n", b.name)
	}
	host, err := hostRoom()
	if err != nil {
		return nil, err
	}
	if err := host.unused(ctx, b.name); err != nil {
		log.Close()
		return nil, err
	}
	if v.Spec.Address != "" {
		// A lab has one address for its adopter, so runs in it take turns.
		free, err := host.turn(ctx, v.Spec.Address, b.name)
		if err != nil {
			return nil, err
		}
		b.free = free
	}
	started, err := host.take(ctx, b.name)
	if err != nil {
		if b.free != nil {
			b.free()
		}
		log.Close()
		return nil, err
	}
	err = b.vagrant(ctx, "up", "--no-tty")
	if ctx.Err() != nil {
		// Cut off part way: libvirt may still be starting the box, and there
		// is nothing in it to keep. It goes before the next run counts.
		err := errors.Join(ctx.Err(), b.destroy())
		started()
		return nil, fmt.Errorf("vagrant up: %w (see %s)", err, log.Name())
	}
	started()
	if err != nil {
		return b, fmt.Errorf("vagrant up: %w (see %s)", err, log.Name())
	}
	cfg, err := b.output("vagrant", "ssh-config", b.name)
	if err != nil {
		return b, fmt.Errorf("vagrant ssh-config: %w", err)
	}
	b.sshCfg = filepath.Join(dir, "ssh_config")
	return b, os.WriteFile(b.sshCfg, cfg, 0o600)
}

// vagrantEnv is the operator's environment without the adopter's key: the
// Vagrantfile passes the provisioner only what it names, but nothing here
// needs the key either.
func vagrantEnv(env []string, extra ...string) []string {
	out := []string{}
	for _, kv := range env {
		k, _, _ := strings.Cut(kv, "=")
		if k == "CLAUDE_CODE_OAUTH_TOKEN" || k == "ANTHROPIC_API_KEY" || strings.HasPrefix(k, "PT_VM_") || k == "VAGRANT_DOTFILE_PATH" {
			continue
		}
		out = append(out, kv)
	}
	return append(out, extra...)
}

func (b *box) vagrant(ctx context.Context, args ...string) error {
	c := exec.CommandContext(ctx, "vagrant", args...)
	c.Dir, c.Env, c.Stdout, c.Stderr = b.vmDir, b.env, b.log, b.log
	return c.Run()
}

func (b *box) output(name string, args ...string) ([]byte, error) {
	c := exec.Command(name, args...)
	c.Dir, c.Env, c.Stderr = b.vmDir, b.env, b.log
	return c.Output()
}

// destroy removes the box. An error means it may still be there, holding its
// memory and its place, and says how to stop it.
func (b *box) destroy() (err error) {
	fmt.Fprintf(b.log, "pt: destroying %s\n", b.name)
	c := exec.Command("vagrant", "destroy", "-f", b.name)
	c.Dir, c.Env, c.Stdout, c.Stderr = b.vmDir, b.env, b.log, b.log
	if err = c.Run(); err != nil {
		err = fmt.Errorf("%s was not destroyed: %w. If it is still up, stop it with `virsh -c %s destroy %s`", b.name, err, libvirtURI, b.name)
	}
	for _, vol := range b.vols {
		// vagrant destroy removes the disks attached to the domain; this
		// is for a box that never got that far.
		if exec.Command("virsh", "-c", libvirtURI, "vol-info", "--pool", mediaPool, vol).Run() != nil {
			continue
		}
		if out, err := exec.Command("virsh", "-c", libvirtURI, "vol-delete", "--pool", mediaPool, vol).CombinedOutput(); err != nil {
			fmt.Fprintf(b.log, "pt: vol-delete %s: %v: %s\n", vol, err, out)
		}
	}
	b.log.Close()
	if b.free != nil {
		b.free()
	}
	return err
}

// sshArgs runs script on the box as user, through bash -c.
func (b *box) sshArgs(user, script string) []string {
	return []string{"-F", b.sshCfg, "-l", user, "-o", "BatchMode=yes", "-o", "LogLevel=ERROR", b.name, "bash -c " + shellQuote(script)}
}

func (b *box) ssh(user string, stdin io.Reader, stdout io.Writer, script string) error {
	c := exec.Command("ssh", b.sshArgs(user, script)...)
	c.Stdin, c.Stdout, c.Stderr = stdin, stdout, b.log
	if stdout == nil {
		c.Stdout = b.log
	}
	return c.Run()
}

func shellQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// GateName is the libvirt network filter a target's VMs carry.
func GateName(targetID string) string { return "pt-gate-" + targetID }

// RenderGate puts the filter's name into the target's gate.xml.
func RenderGate(xml []byte, name string) ([]byte, error) {
	if !bytes.Contains(xml, []byte("{{name}}")) {
		return nil, errors.New("gate.xml has no {{name}}")
	}
	return bytes.ReplaceAll(xml, []byte("{{name}}"), []byte(name)), nil
}

var uuidRe = regexp.MustCompile(`<uuid>[0-9a-fA-F-]+</uuid>`)

// WithUUID gives a filter definition the UUID of the one already defined.
func WithUUID(def, current []byte) []byte {
	u := uuidRe.Find(current)
	if u == nil || uuidRe.Match(def) {
		return def
	}
	i := bytes.Index(def, []byte("<filter "))
	j := bytes.IndexByte(def[max(i, 0):], '>')
	if i < 0 || j < 0 {
		return def
	}
	at := i + j + 1
	return append(append(append([]byte{}, def[:at]...), append([]byte("\n  "), u...)...), def[at:]...)
}

// gate proves the probe can see the host before the filter is on (a proof
// that cannot fail proves nothing), defines the filter, puts it on every
// NIC, checks libvirt kept it, and proves it from inside.
func (b *box) gate(v VM) error {
	prove, err := os.ReadFile(filepath.Join(b.vmDir, "prove.sh"))
	if err != nil {
		return err
	}
	if err := b.ssh("vagrant", bytes.NewReader(prove), nil, `cat > /tmp/pt-prove.sh`); err != nil {
		return fmt.Errorf("copy prove.sh: %w", err)
	}
	hosts := strings.Join(HostAddrs(), " ")
	fmt.Fprintln(b.log, "pt: gate control: the probe must see the host before the filter is on")
	if err := b.ssh("vagrant", nil, nil, "sudo sh /tmp/pt-prove.sh "+hosts); err == nil {
		return errors.New("gate control: the probe reached nothing on the host with no filter on, so it cannot tell a gate from no gate")
	}
	raw, err := os.ReadFile(filepath.Join(b.vmDir, "gate.xml"))
	if err != nil {
		return err
	}
	name := GateName(v.TargetID)
	xml, err := RenderGate(raw, name)
	if err != nil {
		return err
	}
	// Redefining a filter by name needs the UUID it already has.
	if cur, err := exec.Command("virsh", "-c", libvirtURI, "nwfilter-dumpxml", name).Output(); err == nil {
		xml = WithUUID(xml, cur)
	}
	gx := filepath.Join(b.dir, "gate.xml")
	if err := os.WriteFile(gx, xml, 0o644); err != nil {
		return err
	}
	if out, err := exec.Command("virsh", "-c", libvirtURI, "nwfilter-define", gx).CombinedOutput(); err != nil {
		return fmt.Errorf("nwfilter-define: %v: %s", err, out)
	}
	live, err := exec.Command("virsh", "-c", libvirtURI, "dumpxml", b.name).Output()
	if err != nil {
		return fmt.Errorf("dumpxml: %w", err)
	}
	ifaces := Interfaces(string(live))
	want := 1
	if v.Spec.Network != "" {
		want = 2 // the management and the lab NIC
	}
	if len(ifaces) < want {
		return fmt.Errorf("want %d NICs, found %d", want, len(ifaces))
	}
	for i, ifc := range ifaces {
		f := filepath.Join(b.dir, fmt.Sprintf("iface-%d.xml", i))
		if err := os.WriteFile(f, []byte(WithFilter(ifc, name)), 0o644); err != nil {
			return err
		}
		if out, err := exec.Command("virsh", "-c", libvirtURI, "update-device", b.name, f, "--live").CombinedOutput(); err != nil {
			return fmt.Errorf("put the gate on NIC %d: %v: %s", i, err, out)
		}
	}
	dump, err := exec.Command("virsh", "-c", libvirtURI, "dumpxml", b.name).Output()
	if err != nil {
		return err
	}
	if n := strings.Count(string(dump), "<filterref filter='"+name+"'"); n != len(ifaces) {
		return fmt.Errorf("the gate is on %d of %d NICs", n, len(ifaces))
	}
	fmt.Fprintln(b.log, "pt: gate proof")
	if err := b.ssh("vagrant", nil, nil, "sudo sh /tmp/pt-prove.sh "+hosts+"; r=$?; rm -f /tmp/pt-prove.sh; exit $r"); err != nil {
		return fmt.Errorf("the gate did not hold; see %s", b.log.Name())
	}
	return nil
}

var ifaceRe = regexp.MustCompile(`(?s)<interface .*?</interface>`)
var filterRe = regexp.MustCompile(`\s*<filterref [^>]*?(/>|>.*?</filterref>)`)

// Interfaces are the <interface> elements of a live domain's XML. Each is
// handed back to update-device whole: libvirt refuses a NIC whose driver
// options differ from the live ones, so a rebuilt element will not do.
func Interfaces(domain string) []string { return ifaceRe.FindAllString(domain, -1) }

// WithFilter is the interface with its filter replaced by the gate.
func WithFilter(iface, filter string) string {
	iface = filterRe.ReplaceAllString(iface, "")
	return strings.Replace(iface, "</interface>", "  <filterref filter='"+filter+"'/>\n</interface>", 1)
}

// HostAddrs are this host's IPv4 addresses a VM could reach it by, other
// than Docker's and libvirt's per-guest links: its LAN, tailnet and libvirt
// network addresses. The lab gateway is in prove.sh already.
func HostAddrs() []string {
	var out []string
	ifs, _ := net.Interfaces()
	for _, i := range ifs {
		if i.Flags&net.FlagLoopback != 0 || i.Flags&net.FlagUp == 0 {
			continue
		}
		n := i.Name
		if n == "docker0" || strings.HasPrefix(n, "br-") || strings.HasPrefix(n, "veth") || strings.HasPrefix(n, "vnet") {
			continue
		}
		addrs, _ := i.Addrs()
		for _, a := range addrs {
			if ipn, ok := a.(*net.IPNet); ok && ipn.IP.To4() != nil {
				out = append(out, ipn.IP.String())
			}
		}
	}
	return out
}

// DockerBridge is the Linux bridge behind a Docker network.
func DockerBridge(network string) (string, error) {
	out, err := exec.Command("docker", "network", "inspect", "-f", `{{.Id}} {{index .Options "com.docker.network.bridge.name"}}`, network).Output()
	if err != nil {
		return "", fmt.Errorf("docker network %s: %w (is the lab up?)", network, err)
	}
	f := strings.Fields(string(out))
	if len(f) == 2 && f[1] != "<no" {
		return f[1], nil
	}
	if len(f) >= 1 && len(f[0]) >= 12 {
		return "br-" + f[0][:12], nil
	}
	return "", fmt.Errorf("docker network %s: no bridge in %q", network, out)
}

// push copies the staged workspace to /work, owned by the adopter.
func (b *box) push(ws string) error {
	tar := exec.Command("tar", "-C", ws, "-cf", "-", ".")
	pr, err := tar.StdoutPipe()
	if err != nil {
		return err
	}
	tar.Stderr = b.log
	if err := tar.Start(); err != nil {
		return err
	}
	if err := b.ssh(VMUser, pr, nil, "tar -C /work -xf -"); err != nil {
		return err
	}
	return tar.Wait()
}

// pull replaces the workspace with the box's /work: what the adopter left
// is the run's evidence. It extracts beside the workspace first, so a
// failed copy leaves the staged workspace as it was.
func (b *box) pull(ws string) error {
	tmp := ws + ".vm"
	os.RemoveAll(tmp)
	if err := os.MkdirAll(tmp, 0o755); err != nil {
		return err
	}
	untar := exec.Command("tar", "-C", tmp, "-xf", "-", "--no-same-owner")
	pw, err := untar.StdinPipe()
	if err != nil {
		return err
	}
	untar.Stdout, untar.Stderr = b.log, b.log
	if err := untar.Start(); err != nil {
		return err
	}
	sshErr := b.ssh("vagrant", nil, pw, "sudo tar -C /work -cf - .")
	pw.Close()
	if err := untar.Wait(); err != nil || sshErr != nil {
		return errors.Join(sshErr, err)
	}
	if err := os.RemoveAll(ws); err != nil {
		return err
	}
	return os.Rename(tmp, ws)
}

// collect copies every file with one of names that the adopter left
// outside /work (a Docker volume, say, or a pantry under /mnt) to
// <run>/vm/found/<n>/, with its -wal and -shm beside it: a live SQLite
// database in WAL mode keeps its recent writes there, and the first vm
// run's copy without them was an empty file. found.txt lists where each
// came from. The instance check reads found/ when the workspace has none
// (ADR 0011, amendment 1; ADR 0012).
func (b *box) collect(names []string) {
	var index strings.Builder
	n := 0
	for _, name := range names {
		var list bytes.Buffer
		if err := b.ssh("vagrant", nil, &list, "sudo find / -xdev -name "+shellQuote(name)+" -type f -not -path '/work/*' 2>/dev/null | head -20"); err != nil {
			continue
		}
		for _, p := range strings.Fields(list.String()) {
			n++
			dir := filepath.Join(FoundDir(filepath.Dir(b.dir)), strconv.Itoa(n))
			if err := os.MkdirAll(dir, 0o755); err != nil {
				continue
			}
			for _, suffix := range []string{"", "-wal", "-shm"} {
				var buf bytes.Buffer
				if err := b.ssh("vagrant", nil, &buf, "sudo cat "+shellQuote(p+suffix)); err != nil {
					continue // no -wal or -shm: nothing pending
				}
				os.WriteFile(filepath.Join(dir, name+suffix), buf.Bytes(), 0o600)
			}
			fmt.Fprintf(&index, "%d/%s\t%s\n", n, name, p)
		}
	}
	if n > 0 {
		os.WriteFile(filepath.Join(b.dir, "found.txt"), []byte(index.String()), 0o644)
	}
}

// prepareDir is where a target's prepare step lives on the box while it runs.
const prepareDir = "/root/pt-prepare"

// prepare runs the target's prepare step as root, before the adopter (ADR
// 0016), and removes it: what is left is the machine as its owner had it.
// behind, when set, is the company's own directory of what the adopter is not
// to know (ADR 0018); the step finds it as company/ beside itself.
func (b *box) prepare(dir, company, behind string) error {
	if dir == "" {
		return nil
	}
	fmt.Fprintf(b.log, "pt: prepare %s for %s\n", dir, company)
	if err := b.copyIn(filepath.Join(b.vmDir, dir), prepareDir); err != nil {
		return fmt.Errorf("copy the prepare step in: %w", err)
	}
	if behind != "" {
		if err := b.copyIn(behind, prepareDir+"/company"); err != nil {
			return fmt.Errorf("copy what is behind the company in: %w", err)
		}
	}
	if err := b.ssh("vagrant", nil, nil, "sudo "+prepareDir+"/run "+shellQuote(company)+"; r=$?; sudo rm -rf "+prepareDir+"; exit $r"); err != nil {
		return fmt.Errorf("prepare: %w (see %s)", err, b.log.Name())
	}
	return nil
}

// copyIn puts a directory of this host's on the box, for root only.
func (b *box) copyIn(src, dst string) error {
	tar := exec.Command("tar", "-C", src, "--exclude=__pycache__", "--dereference", "-cf", "-", ".")
	pr, err := tar.StdoutPipe()
	if err != nil {
		return err
	}
	tar.Stderr = b.log
	if err := tar.Start(); err != nil {
		return err
	}
	if err := b.ssh("vagrant", pr, nil, "sudo install -d -m 0700 "+dst+" && sudo tar -C "+dst+" -xf -"); err != nil {
		return err
	}
	return tar.Wait()
}

// ProbeFile is what a target's probe printed after the run, beside FoundDir.
const ProbeFile = "probe.json"

// probe runs the target's probe as root on the box and keeps what it prints
// in <run>/vm/probe.json (ADR 0014): what works on the machine the adopter
// left, for a product whose result is the machine. It goes in after the
// adopter has finished, so the adopter never sees what it looks at.
func (b *box) probe(name string) error {
	if name == "" {
		return nil
	}
	script, err := os.ReadFile(filepath.Join(b.vmDir, name))
	if err != nil {
		return err
	}
	fmt.Fprintf(b.log, "pt: probe %s\n", name)
	if err := b.ssh("vagrant", bytes.NewReader(script), nil, "sudo install -m 0700 /dev/stdin /root/pt-probe"); err != nil {
		return fmt.Errorf("copy the probe in: %w", err)
	}
	var out bytes.Buffer
	runErr := b.ssh("vagrant", nil, &out, "sudo /root/pt-probe")
	// Kept even when it failed: half an answer says where it stopped.
	if err := os.WriteFile(filepath.Join(b.dir, ProbeFile), out.Bytes(), 0o600); err != nil {
		return err
	}
	if runErr != nil {
		return fmt.Errorf("probe: %w (see %s)", runErr, b.log.Name())
	}
	return nil
}

// FoundDir is where the vm backend leaves databases it found outside the
// workspace.
func FoundDir(runDir string) string { return filepath.Join(runDir, "vm", "found") }

// claude runs the adopter over SSH with the prompt on stdin and the
// transcript on stdout. A budget stop kills every process the adopter
// owns on the box.
func (b *box) claude(ctx context.Context, o Options, keyName string) (Result, error) {
	res := Result{Backend: "vm", Enforcement: "sandbox", Permissions: bypassPermissions, Home: "fresh", Transcript: filepath.Join(o.RunDir, "transcript.jsonl")}
	prompt, err := os.Open(o.PromptPath)
	if err != nil {
		return res, err
	}
	defer prompt.Close()
	stderr, err := os.Create(filepath.Join(o.RunDir, "stderr.log"))
	if err != nil {
		return res, err
	}
	defer stderr.Close()
	args := claudeArgs(o, bypassPermissions)
	quoted := make([]string, len(args))
	for i, a := range args {
		quoted[i] = shellQuote(a)
	}
	script := fmt.Sprintf(`cd %s && export %s="$(cat "$HOME/.pt-key")" && rm -f "$HOME/.pt-key" && exec claude %s`,
		ContainerWorkspace, keyName, strings.Join(quoted, " "))
	cmd := exec.CommandContext(ctx, "ssh", b.sshArgs(VMUser, script)...)
	cmd.Stdin, cmd.Stderr = prompt, stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return res, err
	}
	var stopped atomic.Bool
	kill := func() {
		_ = b.ssh("vagrant", nil, nil, "sudo pkill -KILL -u "+VMUser)
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
	}
	tw, err := newTranscriptWriter(o.RunDir, o.ActionBudget, func() { stopped.Store(true); kill() })
	if err != nil {
		return res, err
	}
	res.Started = time.Now().UTC()
	if err := cmd.Start(); err != nil {
		tw.close()
		return res, fmt.Errorf("ssh: %w", err)
	}
	copyErr := tw.copyFrom(stdout)
	waitErr := cmd.Wait()
	res.Finished = time.Now().UTC()
	tw.close()
	res.ToolCalls, res.CostUSD = tw.toolCalls, tw.cost
	var exit *exec.ExitError
	switch {
	case stopped.Load():
		res.Stopped = "budget"
	case waitErr == nil && tw.final:
		res.Stopped = "completed"
	case errors.As(waitErr, &exit):
		res.Stopped, res.ExitCode = "error", exit.ExitCode()
	case waitErr != nil:
		res.Stopped, res.ExitCode = "error", -1
	default:
		res.Stopped = "error"
	}
	if copyErr != nil {
		return res, copyErr
	}
	if res.Stopped == "error" {
		return res, fmt.Errorf("adopter on the vm exited %d: %s", res.ExitCode, tw.why(filepath.Join(o.RunDir, "stderr.log")))
	}
	return res, nil
}
