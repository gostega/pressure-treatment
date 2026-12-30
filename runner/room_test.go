package runner

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestOurBoxes(t *testing.T) {
	got := ourBoxes("test_default\npt-2026-12-30-a-01\n\nvm_default\npt-hands\n")
	if want := []string{"pt-2026-12-30-a-01", "pt-hands"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestBoxLimit(t *testing.T) {
	for env, want := range map[string]int{"": maxBoxes, "1": 1, "8": 8} {
		if got, err := boxLimit(env); err != nil || got != want {
			t.Errorf("%q: got %d, %v, want %d", env, got, err, want)
		}
	}
	for _, env := range []string{"0", "-1", "two"} {
		if _, err := boxLimit(env); err == nil {
			t.Errorf("%q was taken as a limit", env)
		}
	}
}

// host is libvirt, as far as counting goes.
type host struct {
	sync.Mutex
	up   []string
	most int
}

func (h *host) running(context.Context) ([]string, error) {
	h.Lock()
	defer h.Unlock()
	return append([]string{}, h.up...), nil
}

func (h *host) start(name string) {
	h.Lock()
	defer h.Unlock()
	h.up = append(h.up, name)
	h.most = max(h.most, len(h.up))
}

func (h *host) stop(name string) {
	h.Lock()
	defer h.Unlock()
	for i, b := range h.up {
		if b == name {
			h.up = append(h.up[:i:i], h.up[i+1:]...)
			return
		}
	}
}

func TestNoMoreBoxesThanTheLimit(t *testing.T) {
	h := &host{}
	dir := t.TempDir()
	var wg sync.WaitGroup
	for _, name := range []string{"pt-a", "pt-b", "pt-c", "pt-d", "pt-e", "pt-f"} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r := room{dir: dir, limit: 2, every: 2 * time.Millisecond, running: h.running, say: &strings.Builder{}}
			started, err := r.take(context.Background(), name)
			if err != nil {
				t.Error(err)
				return
			}
			time.Sleep(5 * time.Millisecond) // between being let in and being there
			h.start(name)
			time.Sleep(20 * time.Millisecond) // installing, then the run
			started()
			h.stop(name)
		}()
	}
	wg.Wait()
	if h.most != 2 {
		t.Fatalf("%d boxes were up at once, want 2", h.most)
	}
}

func TestWaitingSaysForWhatAndCanBeStopped(t *testing.T) {
	h := &host{up: []string{"pt-hands"}}
	var said strings.Builder
	r := room{dir: t.TempDir(), limit: 1, every: time.Millisecond, running: h.running, say: &said}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	if _, err := r.take(ctx, "pt-next"); err == nil {
		t.Fatal("it was let in to a full host")
	}
	if got := said.String(); strings.Count(got, "\n") != 1 || !strings.Contains(got, "pt-hands") {
		t.Fatalf("it said %q, want one line naming pt-hands", got)
	}
	// Giving up lets the next one try.
	h.stop("pt-hands")
	started, err := r.take(context.Background(), "pt-next")
	if err != nil {
		t.Fatal(err)
	}
	started()
}

func TestALabsOneAddress(t *testing.T) {
	h := &host{}
	r := room{dir: t.TempDir(), limit: 3, every: time.Millisecond, running: h.running, say: &strings.Builder{}}
	soon := func() context.Context {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
		t.Cleanup(cancel)
		return ctx
	}
	const lab = "172.28.0.60/24" // as a target writes it
	free, err := r.turn(soon(), lab, "pt-kept")
	if err != nil {
		t.Fatal(err)
	}
	h.start("pt-kept")
	if _, err := r.turn(soon(), lab, "pt-next"); err == nil {
		t.Fatal("two runs had the address")
	}
	free() // its runner ends, and --keep leaves the box up
	var said strings.Builder
	r.say = &said
	if _, err := r.turn(soon(), lab, "pt-next"); err == nil {
		t.Fatal("a kept box's address was given away")
	}
	if !strings.Contains(said.String(), "pt-kept") {
		t.Fatalf("it said %q, which doesn't name the box", said.String())
	}
	other, err := r.turn(soon(), "172.28.0.61/24", "pt-elsewhere")
	if err != nil {
		t.Fatal(err)
	}
	other()
	h.stop("pt-kept")
	free, err = r.turn(soon(), lab, "pt-next")
	if err != nil {
		t.Fatal(err)
	}
	free()
}

func TestARunsOwnBoxIsNotWaitedFor(t *testing.T) {
	h := &host{up: []string{"pt-other"}}
	r := room{running: h.running}
	if err := r.unused(context.Background(), "pt-again"); err != nil {
		t.Fatal(err)
	}
	h.start("pt-again")
	if err := r.unused(context.Background(), "pt-again"); err == nil || !strings.Contains(err.Error(), "destroy pt-again") {
		t.Fatalf("got %v, want an error that says how to stop pt-again", err)
	}
}

func TestABoxThatWontGoIsNamed(t *testing.T) {
	bin := t.TempDir()
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	if err := os.WriteFile(filepath.Join(bin, "vagrant"), []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	log, err := os.Create(filepath.Join(bin, "vm.log"))
	if err != nil {
		t.Fatal(err)
	}
	b := &box{name: "pt-stuck", vmDir: bin, log: log}
	if err := b.destroy(); err == nil || !strings.Contains(err.Error(), "destroy pt-stuck") {
		t.Fatalf("got %v, want an error that says how to stop pt-stuck", err)
	}
}

// A stand-in vagrant that is killed during `up`, and whose box libvirt starts
// all the same. Nobody else may count until that box is gone, --keep or not.
func TestACutOffStartHoldsTheRoomUntilItsBoxIsGone(t *testing.T) {
	bin, cache, run := t.TempDir(), t.TempDir(), t.TempDir()
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	t.Setenv("XDG_CACHE_HOME", cache)
	t.Setenv("PT_TEST", bin)
	for name, script := range map[string]string{
		"virsh": `cat "$PT_TEST/up" 2>/dev/null; exit 0`,
		"vagrant": `case $1 in
up) (sleep 0.3; echo "$PT_VM_NAME" > "$PT_TEST/up") & touch "$PT_TEST/began"; sleep 30 ;;
destroy) sleep 0.6
  flock -n "$XDG_CACHE_HOME/pressure-treatment/starting.lock" true && echo free > "$PT_TEST/lock" || echo held > "$PT_TEST/lock"
  rm -f "$PT_TEST/up" ;;
esac`,
	} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"+script+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		for i := 0; i < 500; i++ {
			if _, err := os.Stat(filepath.Join(bin, "began")); err == nil {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
		cancel()
	}()
	box, err := VM{TargetDir: t.TempDir()}.up(ctx, Options{RunDir: run, Keep: true})
	if box != nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("got a box: %v, and %v; want no box and a cancelled start", box != nil, err) // a box holds the whole environment
	}
	if got, _ := os.ReadFile(filepath.Join(bin, "lock")); string(got) != "held\n" {
		t.Fatalf("while the box was being destroyed the lock was %q, want held", got)
	}
	if _, err := os.Stat(filepath.Join(bin, "up")); err == nil {
		t.Fatal("the box was left up")
	}
	// And afterwards the next one gets in.
	r := room{dir: filepath.Join(cache, "pressure-treatment"), limit: 1, every: time.Millisecond, running: runningBoxes, say: &strings.Builder{}}
	soon, stop := context.WithTimeout(context.Background(), 5*time.Second)
	defer stop()
	started, err := r.take(soon, "pt-next")
	if err != nil {
		t.Fatal(err)
	}
	started()
}
