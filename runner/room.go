package runner

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// One person can have several runs going on one host, all from one account:
// the lock files are in that account's cache folder. Each box is 4 GB
// and two cores, so there is a limit on how many are up at once, and a run
// that finds the host full waits for one to go. What is counted is the boxes
// libvirt has running, so one left up with --keep counts too.

// maxBoxes is the limit when PT_VM_MAX doesn't say.
const maxBoxes = 3

func boxLimit(env string) (int, error) {
	if env == "" {
		return maxBoxes, nil
	}
	n, err := strconv.Atoi(env)
	if err != nil || n < 1 {
		return 0, fmt.Errorf("PT_VM_MAX is %q: it must be 1 or more", env)
	}
	return n, nil
}

// ourBoxes picks this runner's boxes out of `virsh list --name`.
func ourBoxes(list string) []string {
	var out []string
	for _, name := range strings.Fields(list) {
		if strings.HasPrefix(name, "pt-") {
			out = append(out, name)
		}
	}
	return out
}

func runningBoxes(ctx context.Context) ([]string, error) {
	out, err := exec.CommandContext(ctx, "virsh", "-c", libvirtURI, "list", "--name").Output()
	if err != nil {
		return nil, fmt.Errorf("virsh list: %w", err)
	}
	return ourBoxes(string(out)), nil
}

// room is the wait for a place on the host.
type room struct {
	dir     string // where the lock files are
	limit   int
	every   time.Duration
	running func(context.Context) ([]string, error)
	say     io.Writer
}

func hostRoom() (room, error) {
	limit, err := boxLimit(os.Getenv("PT_VM_MAX"))
	if err != nil {
		return room{}, err
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		return room{}, err
	}
	return room{dir: filepath.Join(cache, "pressure-treatment"), limit: limit, every: 10 * time.Second, running: runningBoxes, say: os.Stderr}, nil
}

// unused fails if box name is up already, left by an earlier try of the same
// run. Waiting for it would never end, and starting it would give the adopter
// a used box.
func (r room) unused(ctx context.Context, name string) error {
	up, err := r.running(ctx)
	if err != nil {
		return err
	}
	if slices.Contains(up, name) {
		return fmt.Errorf("%s is still up from an earlier try of this run: stop it with `virsh -c %s destroy %s`, then stage a new run", name, libvirtURI, name)
	}
	return nil
}

// take waits until box name may be started. The caller starts it, and calls
// started when it is up, or is certainly not going to be. Only one run at a
// time is between the counting and its box being there to count.
func (r room) take(ctx context.Context, name string) (started func(), err error) {
	free, err := r.lock(ctx, "starting", "another run is starting its box")
	if err != nil {
		return nil, err
	}
	said := ""
	for {
		up, err := r.running(ctx)
		if err != nil {
			free()
			return nil, err
		}
		if len(up) < r.limit {
			break
		}
		if now := strings.Join(up, ", "); now != said {
			said = now
			fmt.Fprintf(r.say, "pt: waiting for room: %d of %d boxes are up (%s)\n", len(up), r.limit, now)
		}
		if err := sleep(ctx, r.every); err != nil {
			free()
			return nil, err
		}
	}
	// Installing takes minutes and needn't be waited for: the box counts as
	// soon as libvirt has it running. A run that is cut off here still has the
	// lock, because its box may yet come up.
	ctx, stop := context.WithCancel(context.WithoutCancel(ctx))
	go func() {
		for sleep(ctx, min(r.every, 2*time.Second)) == nil {
			up, err := r.running(ctx)
			if err != nil {
				continue
			}
			for _, b := range up {
				if b == name {
					stop()
				}
			}
		}
		free()
	}()
	return stop, nil
}

// turn waits until box name may have a lab's one address. The lock is let go
// when a runner ends, and a box kept with --keep outlives its runner, so the
// file also says which box had the address last: that one has to be gone too.
func (r room) turn(ctx context.Context, address, name string) (free func(), err error) {
	ip, _, _ := strings.Cut(address, "/") // the target gives it as 172.28.0.60/24
	free, err = r.lock(ctx, "address-"+ip, "another run has "+ip+", the lab's one place")
	if err != nil {
		return nil, err
	}
	file := filepath.Join(r.dir, "address-"+ip+".box")
	last, err := os.ReadFile(file)
	if err != nil && !os.IsNotExist(err) {
		free()
		return nil, err
	}
	for said := false; len(last) > 0; said = true {
		up, err := r.running(ctx)
		if err != nil {
			free()
			return nil, err
		}
		if !slices.Contains(up, string(last)) {
			break
		}
		if !said {
			fmt.Fprintf(r.say, "pt: waiting: %s is still up and has %s, the lab's one place\n", last, ip)
		}
		if err := sleep(ctx, r.every); err != nil {
			free()
			return nil, err
		}
	}
	if err := os.WriteFile(file, []byte(name), 0o644); err != nil {
		free()
		return nil, err
	}
	return free, nil
}

// lock waits for a lock file. The kernel lets go of it if this process dies.
func (r room) lock(ctx context.Context, name, why string) (free func(), err error) {
	if err := os.MkdirAll(r.dir, 0o755); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(filepath.Join(r.dir, name+".lock"), os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, err
	}
	for said := false; ; said = true {
		err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if err == nil {
			var once sync.Once
			return func() { once.Do(func() { f.Close() }) }, nil
		}
		if err != syscall.EWOULDBLOCK {
			f.Close()
			return nil, fmt.Errorf("lock %s: %w", f.Name(), err)
		}
		if !said {
			fmt.Fprintf(r.say, "pt: waiting: %s\n", why)
		}
		if err := sleep(ctx, r.every); err != nil {
			f.Close()
			return nil, err
		}
	}
}

func sleep(ctx context.Context, d time.Duration) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(d):
		return nil
	}
}
