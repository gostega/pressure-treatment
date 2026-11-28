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
	Database string           `json:"database,omitempty"` // workspace-relative
	Stages   map[string]Stage `json:"stages"`
	Error    string           `json:"error,omitempty"`
}

// Timeouts, variables so tests can shorten them.
var (
	ReadyTimeout = 30 * time.Second
	CheckTimeout = 2 * time.Minute
)

// Check runs the target's instance check. checkout is the product as staged;
// scratch is an empty directory of the operator's for the copied database.
func Check(tg target.Target, workspace, checkout, scratch string) Report {
	in := tg.Instance
	if in == nil {
		return Report{Error: "target declares no instance"}
	}
	db, err := findDatabase(workspace, in.Database)
	if err != nil {
		return Report{Error: err.Error()}
	}
	rel, _ := filepath.Rel(workspace, db)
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
	port, err := freePort()
	if err != nil {
		rep.Error = err.Error()
		return rep
	}
	bin := filepath.Join(checkout, in.Binary)
	cmd := exec.Command(bin)
	cmd.Dir = scratch
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + scratch}
	r := strings.NewReplacer("{database}", dbCopy, "{port}", fmt.Sprint(port))
	keys := make([]string, 0, len(in.Env))
	for k := range in.Env {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		cmd.Env = append(cmd.Env, k+"="+r.Replace(in.Env[k]))
	}
	var logs bytes.Buffer
	cmd.Stdout, cmd.Stderr = &logs, &logs
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		rep.Error = fmt.Sprintf("start %s: %v", in.Binary, err)
		return rep
	}
	defer stop(cmd)
	url := fmt.Sprintf("http://127.0.0.1:%d", port)
	if err := waitReady(url+in.Ready, cmd); err != nil {
		rep.Error = fmt.Sprintf("%s did not answer %s: %v; its output: %s", in.Binary, in.Ready, err, tail(logs.String(), 400))
		return rep
	}
	ctx, cancel := context.WithTimeout(context.Background(), CheckTimeout)
	defer cancel()
	cr := strings.NewReplacer("{target}", tg.Dir, "{url}", url)
	args := make([]string, len(in.Check))
	for i, a := range in.Check {
		args[i] = cr.Replace(a)
	}
	check := exec.CommandContext(ctx, args[0], args[1:]...)
	check.Dir = scratch
	var stderr bytes.Buffer
	check.Stderr = &stderr
	out, err := check.Output()
	if err != nil {
		rep.Error = fmt.Sprintf("checker: %v: %s", err, tail(stderr.String(), 400))
		return rep
	}
	var got struct {
		Stages map[string]Stage `json:"stages"`
		Error  string           `json:"error"`
	}
	if err := json.Unmarshal(out, &got); err != nil {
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
		return "", fmt.Errorf("no %s anywhere in the workspace: the adopter's instance never wrote one", name)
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

func waitReady(url string, cmd *exec.Cmd) error {
	exited := make(chan struct{})
	go func() { cmd.Process.Wait(); close(exited) }()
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
