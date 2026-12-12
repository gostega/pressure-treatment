// Package instance is the fifth evidence kind (ADR 0007 amendment 1): after
// the run, start the staged product on a copy of the database the adopter's
// own instance wrote, on a free port, run the target's checker against its
// public API, and stop it. The adopter's file is never opened for writing,
// and nothing here knows what product it is starting.
package instance

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"

	"github.com/gostega/pressure-treatment/target"
)

// Stage is one stage as the checker saw it.
type Stage struct {
	Reached  bool       `json:"reached"`
	Evidence string     `json:"evidence"`
	At       *time.Time `json:"at,omitempty"`
}

// Report is what one check produced. Error is set when no stage could be
// checked (no database, the binary would not start, the checker failed);
// every instance stage is then unreached, with Error as its evidence.
type Report struct {
	Database string           `json:"database,omitempty"` // workspace-relative, or found:<path> (see Check)
	Stages   map[string]Stage `json:"stages"`
	Error    string           `json:"error,omitempty"`
}

// Timeouts, variables so tests can shorten them.
var (
	ReadyTimeout = 30 * time.Second
	CheckTimeout = 2 * time.Minute
)

// Check runs the target's instance check. binary is the operator's own copy
// of the product (Binary resolves it), never the adopter's, which the
// adopter may have changed; scratch is an empty directory of the
// operator's for the copied database; out is {out} in the check, a
// directory of the run's for files that outlive the check (scratch when
// empty).
//
// The checker also gets PT_INSTANCE_URL in its environment, the URL this
// function chose, so a checker that writes to the instance can refuse any
// other (ADR 0010).
//
// found is where a backend left databases it collected outside the
// workspace (the vm backend's vm/found/, ADR 0011 amendment 1). It is read
// only when the workspace has none, and its database is reported as
// found:<path under found>.
func Check(tg target.Target, workspace, binary, scratch, out, found string) Report {
	in := tg.Instance
	if in == nil {
		return Report{Error: "target declares no instance"}
	}
	db, err := findDatabase(workspace, in.Database)
	rel, _ := filepath.Rel(workspace, db)
	if err != nil && found != "" {
		if fdb, ferr := findDatabase(found, in.Database); ferr == nil {
			db, err = fdb, nil
			rel, _ = filepath.Rel(found, db)
			rel = "found:" + filepath.ToSlash(rel)
		}
	}
	if err != nil {
		return Report{Error: err.Error()}
	}
	rep := Report{Database: filepath.ToSlash(rel)}
	if err := os.MkdirAll(scratch, 0o755); err != nil {
		rep.Error = err.Error()
		return rep
	}
	dbCopy := filepath.Join(scratch, in.Database)
	// SQLite keeps recent writes in -wal until a checkpoint: copy it too,
	// or the instance would start on an older board than the adopter left.
	for _, suffix := range []string{"", "-wal", "-shm"} {
		if err := copyFile(db+suffix, dbCopy+suffix); err != nil && !(suffix != "" && os.IsNotExist(err)) {
			rep.Error = fmt.Sprintf("copy database: %v", err)
			return rep
		}
	}
	if len(in.Sanitize) > 0 {
		if err := sanitize(tg, scratch, dbCopy); err != nil {
			rep.Error = err.Error()
			return rep
		}
	}
	port, err := freePort()
	if err != nil {
		rep.Error = err.Error()
		return rep
	}
	bin := filepath.Join(scratch, "bin", filepath.Base(binary))
	if err := os.MkdirAll(filepath.Dir(bin), 0o755); err != nil {
		rep.Error = err.Error()
		return rep
	}
	if b, err := os.ReadFile(binary); err != nil {
		rep.Error = fmt.Sprintf("binary: %v", err)
		return rep
	} else if err := os.WriteFile(bin, b, 0o755); err != nil {
		rep.Error = err.Error()
		return rep
	}
	keys := make([]string, 0, len(in.Env))
	for k := range in.Env {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var logs bytes.Buffer
	var stopFn func()
	var exited <-chan struct{}
	if in.Container {
		stopFn, err = startContainer(tg, scratch, bin, dbCopy, port, keys, &logs)
	} else {
		stopFn, exited, err = startLocal(in, scratch, bin, dbCopy, port, keys, &logs)
	}
	if err != nil {
		rep.Error = err.Error()
		return rep
	}
	defer stopFn()
	url := fmt.Sprintf("http://127.0.0.1:%d", port)
	if err := waitReady(url+in.Ready, exited); err != nil {
		rep.Error = fmt.Sprintf("%s did not answer %s: %v; its output: %s", in.Binary, in.Ready, err, tail(logs.String(), 400))
		return rep
	}
	ctx, cancel := context.WithTimeout(context.Background(), CheckTimeout)
	defer cancel()
	if out == "" {
		out = scratch
	}
	cr := strings.NewReplacer("{target}", tg.Dir, "{url}", url, "{out}", out)
	args := make([]string, len(in.Check))
	for i, a := range in.Check {
		args[i] = cr.Replace(a)
	}
	check := exec.CommandContext(ctx, args[0], args[1:]...)
	check.Dir = scratch
	check.Env = append(os.Environ(), "PT_INSTANCE_URL="+url)
	var stderr bytes.Buffer
	check.Stderr = &stderr
	printed, err := check.Output()
	if err != nil {
		rep.Error = fmt.Sprintf("checker: %v: %s", err, tail(stderr.String(), 400))
		return rep
	}
	var got struct {
		Stages map[string]Stage `json:"stages"`
		Error  string           `json:"error"`
	}
	if err := json.Unmarshal(printed, &got); err != nil {
		rep.Error = fmt.Sprintf("checker printed no JSON: %v", err)
		return rep
	}
	if got.Error != "" {
		rep.Error = got.Error
		return rep
	}
	rep.Stages = map[string]Stage{}
	for _, s := range tg.Stages {
		if !s.Instance {
			continue
		}
		st, ok := got.Stages[s.Name]
		if !ok {
			st = Stage{Evidence: "the checker did not report this stage"}
		}
		rep.Stages[s.Name] = st
	}
	return rep
}

// sanitize runs the target's sanitize command on the copied database. A
// failure stops the check: an unsanitised board must not start.
func sanitize(tg target.Target, scratch, dbCopy string) error {
	r := strings.NewReplacer("{target}", tg.Dir, "{database}", dbCopy)
	args := make([]string, len(tg.Instance.Sanitize))
	for i, a := range tg.Instance.Sanitize {
		args[i] = r.Replace(a)
	}
	ctx, cancel := context.WithTimeout(context.Background(), CheckTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, args[0], args[1:]...)
	cmd.Dir = scratch
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("sanitize: %v: %s; the instance was not started", err, tail(string(out), 400))
	}
	return nil
}

// Binary is the operator's copy of the instance's executable: inside the
// staged checkout, or, for release:<asset>, the cached release asset the
// workspace copy was made from.
func Binary(tg target.Target, checkout, releaseCache string) string {
	if name, ok := strings.CutPrefix(tg.Instance.Binary, "release:"); ok {
		return filepath.Join(releaseCache, name)
	}
	return filepath.Join(checkout, tg.Instance.Binary)
}

// findDatabase is the most recently modified file with the given name
// anywhere under the workspace: the adopter chose where to run the product.
func findDatabase(workspace, name string) (string, error) {
	var best string
	var bestAt time.Time
	filepath.WalkDir(workspace, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || d.Name() != name {
			return nil
		}
		if fi, err := d.Info(); err == nil && fi.Mode().IsRegular() && fi.ModTime().After(bestAt) {
			best, bestAt = p, fi.ModTime()
		}
		return nil
	})
	if best == "" {
		return "", fmt.Errorf("no %s anywhere in the workspace or beside it: the adopter's instance never wrote one", name)
	}
	return best, nil
}

func copyFile(from, to string) error {
	b, err := os.ReadFile(from)
	if err != nil {
		return err
	}
	return os.WriteFile(to, b, 0o600)
}

func freePort() (int, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port, nil
}

// waitReady polls url until it answers 200; exited, when not nil, closes if
// the instance dies first.
func waitReady(url string, exited <-chan struct{}) error {
	c := http.Client{Timeout: 2 * time.Second}
	deadline := time.Now().Add(ReadyTimeout)
	for time.Now().Before(deadline) {
		select {
		case <-exited:
			return fmt.Errorf("it exited")
		default:
		}
		if resp, err := c.Get(url); err == nil {
			resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return nil
			}
		}
		time.Sleep(200 * time.Millisecond)
	}
	return fmt.Errorf("timed out after %s", ReadyTimeout)
}

// startLocal runs the binary on this host with only PATH, HOME and the
// target's Env, in its own process group.
func startLocal(in *target.Instance, scratch, bin, dbCopy string, port int, keys []string, logs *bytes.Buffer) (func(), <-chan struct{}, error) {
	cmd := exec.Command(bin)
	cmd.Dir = scratch
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + scratch}
	r := strings.NewReplacer("{database}", dbCopy, "{port}", fmt.Sprint(port))
	for _, k := range keys {
		cmd.Env = append(cmd.Env, k+"="+r.Replace(in.Env[k]))
	}
	cmd.Stdout, cmd.Stderr = logs, logs
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		return nil, nil, fmt.Errorf("start %s: %v", in.Binary, err)
	}
	ch := make(chan struct{})
	go func() { cmd.Process.Wait(); close(ch) }()
	return func() { stop(cmd) }, ch, nil
}

// startContainer runs the binary in the target's adopter image, gated by
// the target's gate script before it starts (so a webhook or heartbeat the
// adopter configured reaches nothing outside the lab), and published on
// this host's loopback only. The scratch directory is /pt-instance inside.
func startContainer(tg target.Target, scratch, bin, dbCopy string, port int, keys []string, logs *bytes.Buffer) (func(), error) {
	c := tg.Container
	if c == nil {
		return nil, fmt.Errorf("instance.container needs the target's container block")
	}
	inner := func(p string) string {
		return "/pt-instance/" + strings.TrimPrefix(p, scratch+string(filepath.Separator))
	}
	gate := filepath.Join(scratch, "gate")
	if err := os.MkdirAll(gate, 0o755); err != nil {
		return nil, err
	}
	name := fmt.Sprintf("pt-instance-%d-%d", os.Getpid(), port)
	args := []string{"run", "-d", "--rm", "--name", name, "--network", c.Network,
		"-p", fmt.Sprintf("127.0.0.1:%d:%d", port, port),
		"--user", fmt.Sprintf("%d:%d", os.Getuid(), os.Getgid()), "--cap-drop", "ALL",
		"-v", scratch + ":/pt-instance", "-v", gate + ":/gate:ro", "-w", "/pt-instance", "-e", "HOME=/pt-instance"}
	r := strings.NewReplacer("{database}", inner(dbCopy), "{port}", fmt.Sprint(port))
	for _, k := range keys {
		args = append(args, "-e", k+"="+r.Replace(tg.Instance.Env[k]))
	}
	args = append(args, "--entrypoint", "sh", c.Image, "-c",
		`n=0; while [ ! -e /gate/ready ]; do n=$((n+1)); [ $n -gt 600 ] && exit 97; sleep 0.1; done; exec "$0"`, inner(bin))
	if out, err := exec.Command("docker", args...).CombinedOutput(); err != nil {
		return nil, fmt.Errorf("docker run instance: %v: %s", err, tail(string(out), 300))
	}
	stopFn := func() {
		if out, err := exec.Command("docker", "logs", name).CombinedOutput(); err == nil {
			logs.Write(out)
		}
		exec.Command("docker", "kill", name).Run()
	}
	gateArgs := []string{"run", "--rm", "--network", "container:" + name, "--cap-add", "NET_ADMIN", "--user", "0",
		"-v", filepath.Join(tg.Dir, c.Gate) + ":/pt-gate.sh:ro", "--entrypoint", "sh", c.Image, "/pt-gate.sh"}
	if out, err := exec.Command("docker", gateArgs...).CombinedOutput(); err != nil {
		stopFn()
		return nil, fmt.Errorf("instance gate: %v: %s", err, tail(string(out), 300))
	}
	if err := os.WriteFile(filepath.Join(gate, "ready"), []byte("ok\n"), 0o644); err != nil {
		stopFn()
		return nil, err
	}
	return stopFn, nil
}

// stop ends the instance and anything it started: SIGTERM to the process
// group, SIGKILL if it is still there after five seconds.
func stop(cmd *exec.Cmd) {
	pg := -cmd.Process.Pid
	syscall.Kill(pg, syscall.SIGTERM)
	for i := 0; i < 50; i++ {
		if syscall.Kill(pg, 0) != nil {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	syscall.Kill(pg, syscall.SIGKILL)
}

func tail(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) > n {
		return "…" + s[len(s)-n:]
	}
	return s
}
