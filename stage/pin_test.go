package stage

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gostega/pressure-treatment/company"
)

func TestWorldProvenance(t *testing.T) {
	p := filepath.Join(t.TempDir(), "world.yaml")
	os.WriteFile(p, []byte("supaverse_version: 0.2.0\nseed: 20261008\nspec:\n  seed: 1\n"), 0o644)
	v, s, err := worldProvenance(p)
	if err != nil || v != "0.2.0" || s != "20261008" {
		t.Fatalf("got %q %q %v", v, s, err)
	}
}

// A bundle whose world.yaml disagrees with the company's pin is refused
// before anything is staged.
func TestCheckBundlePinRefusesVersionMismatch(t *testing.T) {
	sv := t.TempDir()
	b := filepath.Join(sv, "bundles", "x")
	os.MkdirAll(b, 0o755)
	os.WriteFile(filepath.Join(b, "world.yaml"), []byte("supaverse_version: 0.2.0\nseed: 7\n"), 0o644)
	c := company.Company{ID: "x", Bundle: "bundles/x", SupaverseVersion: "0.1.1", Seed: 7, SupaverseCommit: "HEAD"}
	_, err := checkBundlePin(sv, c)
	if err == nil || !strings.Contains(err.Error(), "0.2.0") {
		t.Fatalf("expected a version mismatch, got %v", err)
	}
	c.SupaverseVersion = "0.2.0"
	c.Seed = 8
	if _, err := checkBundlePin(sv, c); err == nil || !strings.Contains(err.Error(), "seed") {
		t.Fatalf("expected a seed mismatch, got %v", err)
	}
}

func TestStopgapDegradationIsDeterministic(t *testing.T) {
	a := keepRow(20261008, "inc-0001", "api-edge")
	for i := 0; i < 3; i++ {
		if keepRow(20261008, "inc-0001", "api-edge") != a {
			t.Fatal("keepRow varies")
		}
	}
	kept, dropped := 0, 0
	for i := 0; i < 300; i++ {
		if keepRow(1, "inc", string(rune('a'+i%26))+string(rune('a'+i/26))) {
			kept++
		} else {
			dropped++
		}
	}
	if dropped < 60 || dropped > 140 {
		t.Errorf("drop share off: kept %d dropped %d", kept, dropped)
	}
	for v, want := range map[float64]string{1: "all", 0.65: "about three quarters", 0.8: "about three quarters", 0.3: "about a quarter", 0.5: "about half", 0.05: "a small share"} {
		if got := share(v); got != want {
			t.Errorf("share(%v) = %q, want %q", v, got, want)
		}
	}
}
