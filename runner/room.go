package runner

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// Several operators can each have a run going on one host. Each box is 4 GB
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

func runningBoxes() ([]string, error) {
	out, err := exec.Command("virsh", "-c", libvirtURI, "list", "--name").Output()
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
	running func() ([]string, error)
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

// take waits until box name may be started. The caller starts it, and calls
// started when that is over, however it went. Only one run at a time is
// between the counting and its box being there to count.
func (r room) take(ctx context.Context, name string) (started func(), err error) {
	free, err := r.lock(ctx, "starting", "another run is starting its box")
	if err != nil {
		return nil, err
	}
	said := ""
	for {
		up, err := r.running()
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
	// soon as libvirt has it running.
	ctx, stop := context.WithCancel(ctx)
	go func() {
		for sleep(ctx, min(r.every, 2*time.Second)) == nil {
			up, err := r.running()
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
