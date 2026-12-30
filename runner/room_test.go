package runner

import (
	"context"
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

func (h *host) running() ([]string, error) {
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
