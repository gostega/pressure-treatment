package runner

import (
	"strings"
	"testing"
)

func TestPartType(t *testing.T) {
	for fs, want := range map[string]string{"vfat": "c", "exfat": "7", "ext4": "83"} {
		if got := partType(fs); got != want {
			t.Errorf("%s: %s, want %s", fs, got, want)
		}
	}
}

// keepScript names each file with -name, quoted, and never follows the
// medium off its own filesystem.
func TestKeepScript(t *testing.T) {
	s := keepScript("/media/admin/FIELD KIT", []string{".code-pantry-target", "ledger.yaml"})
	for _, want := range []string{`cd '/media/admin/FIELD KIT'`, `-xdev`, `-name '.code-pantry-target' -o -name 'ledger.yaml'`, `-size -5M`} {
		if !strings.Contains(s, want) {
			t.Errorf("missing %q in %s", want, s)
		}
	}
}
