package instance

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"sort"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"github.com/gostega/pressure-treatment/target"
)

// A local instance runs in a network namespace of its own with only a
// loopback interface (issue #12): the product cannot take a bind address
// (surfactor v0.10.0 binds every interface), so instead there is no other
// interface to bind. The board is unreachable from the network for as long
// as the check runs, and it cannot call out whatever the sanitiser missed.
// The checker runs in the same namespace, because nothing outside it can
// reach the instance. pt re-executes itself as the namespace's first
// process (an unprivileged user namespace, so no root is needed); the
// child is ChildEnv's value.

// ChildEnv carries the child's job. RunChildIfAsked must run first thing in
// any binary that calls Check: pt's main and this package's tests.
const ChildEnv = "PT_INSTANCE_CHILD"

type childJob struct {
	TargetDir string            `json:"target_dir"`
	Binary    string            `json:"binary"` // the target's name for it, for messages
	Bin       string            `json:"bin"`    // the copy to run
	Scratch   string            `json:"scratch"`
	Database  string            `json:"database"`
	Out       string            `json:"out"`
	Env       map[string]string `json:"env"`
	Ready     string            `json:"ready"`
	Check     []string          `json:"check"`
	ReadyNS   time.Duration     `json:"ready_timeout"`
	CheckNS   time.Duration     `json:"check_timeout"`
}

type childResult struct {
	Printed []byte `json:"printed"`
	Error   string `json:"error"`
}

// RunChildIfAsked runs the namespaced half of a local check and exits when
// this process is that child; otherwise it returns at once.
func RunChildIfAsked() {
	spec := os.Getenv(ChildEnv)
	if spec == "" {
		return
	}
	var job childJob
	var res childResult
	if err := json.Unmarshal([]byte(spec), &job); err != nil {
		res.Error = fmt.Sprintf("instance child: %v", err)
	} else {
		res.Printed, err = runChild(job)
		if err != nil {
			res.Error = err.Error()
		}
	}
	json.NewEncoder(os.Stdout).Encode(res)
	os.Exit(0)
}

// checkIsolated runs the instance and the checker in a fresh network
// namespace and returns what the checker printed.
func checkIsolated(tg target.Target, scratch, bin, dbCopy, out string) ([]byte, error) {
	in := tg.Instance
	job, err := json.Marshal(childJob{
		TargetDir: tg.Dir, Binary: in.Binary, Bin: bin, Scratch: scratch, Database: dbCopy, Out: out,
		Env: in.Env, Ready: in.Ready, Check: in.Check, ReadyNS: ReadyTimeout, CheckNS: CheckTimeout,
	})
	if err != nil {
		return nil, err
	}
	self, err := os.Executable()
	if err != nil {
		return nil, err
	}
	cmd := exec.Command(self)
	cmd.Env = append(os.Environ(), ChildEnv+"="+string(job))
	cmd.SysProcAttr = &syscall.SysProcAttr{
		Cloneflags:                 syscall.CLONE_NEWUSER | syscall.CLONE_NEWNET,
		UidMappings:                []syscall.SysProcIDMap{{ContainerID: 0, HostID: os.Getuid(), Size: 1}},
		GidMappings:                []syscall.SysProcIDMap{{ContainerID: 0, HostID: os.Getgid(), Size: 1}},
		GidMappingsEnableSetgroups: false,
		Pdeathsig:                  syscall.SIGKILL,
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	printed, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("could not start the instance in a network namespace of its own, so it was not started (it would listen on every interface): %v: %s", err, tail(stderr.String(), 300))
	}
	var res childResult
	if err := json.Unmarshal(printed, &res); err != nil {
		return nil, fmt.Errorf("instance child printed no result: %v: %s", err, tail(string(printed)+stderr.String(), 300))
	}
	if res.Error != "" {
		return nil, fmt.Errorf("%s", res.Error)
	}
	return res.Printed, nil
}

// runChild is the namespace's side: loopback up, the instance on a free
// port, the checker, the instance stopped.
func runChild(job childJob) ([]byte, error) {
	if err := loopbackUp(); err != nil {
		return nil, fmt.Errorf("bring up loopback in the instance's network namespace: %v (on Ubuntu 23.10 and later, AppArmor denies unprivileged user namespaces their capabilities unless kernel.apparmor_restrict_unprivileged_userns=0); the instance was not started", err)
	}
	port, err := freePort()
	if err != nil {
		return nil, err
	}
	keys := make([]string, 0, len(job.Env))
	for k := range job.Env {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	cmd := exec.Command(job.Bin)
	cmd.Dir = job.Scratch
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + job.Scratch}
	r := strings.NewReplacer("{database}", job.Database, "{port}", fmt.Sprint(port))
	for _, k := range keys {
		cmd.Env = append(cmd.Env, k+"="+r.Replace(job.Env[k]))
	}
	var logs bytes.Buffer
	cmd.Stdout, cmd.Stderr = &logs, &logs
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true, Pdeathsig: syscall.SIGKILL}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start %s: %v", job.Binary, err)
	}
	exited := make(chan struct{})
	go func() { cmd.Process.Wait(); close(exited) }()
	defer stop(cmd)
	url := fmt.Sprintf("http://127.0.0.1:%d", port)
	if err := waitReady(url+job.Ready, exited, job.ReadyNS); err != nil {
		return nil, fmt.Errorf("%s did not answer %s: %v; its output: %s", job.Binary, job.Ready, err, tail(logs.String(), 400))
	}
	return runChecker(job.TargetDir, job.Check, url, job.Scratch, job.Out, job.CheckNS)
}

// loopbackUp sets lo up: a new network namespace starts with it down.
func loopbackUp() error {
	fd, err := syscall.Socket(syscall.AF_INET, syscall.SOCK_DGRAM, 0)
	if err != nil {
		return err
	}
	defer syscall.Close(fd)
	var ifr [40]byte // struct ifreq: name[16], then flags
	copy(ifr[:], "lo")
	binary.NativeEndian.PutUint16(ifr[16:], syscall.IFF_UP|syscall.IFF_LOOPBACK|syscall.IFF_RUNNING)
	if _, _, e := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), syscall.SIOCSIFFLAGS, uintptr(unsafe.Pointer(&ifr[0]))); e != 0 {
		return e
	}
	return nil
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
