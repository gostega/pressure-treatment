package runner

import (
	"os"
	"os/exec"
	"path/filepath"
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

// keepScript names each file with -name, never follows the medium off its own
// filesystem, and runs whole as root. Run here without sudo on a directory
// with a space in its name, it tars exactly the kept files.
func TestKeepScript(t *testing.T) {
	mnt := filepath.Join(t.TempDir(), "FIELD KIT")
	for _, f := range []string{".code-pantry-target", "manifests/ledger.yaml", "manifests/other.txt", "it's.yaml"} {
		p := filepath.Join(mnt, f)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte("x"), 0o644)
	}
	s := keepScript(mnt, []string{".code-pantry-target", "ledger.yaml", "it's.yaml"})
	if !strings.HasPrefix(s, "sudo sh -c ") || !strings.Contains(s, "-xdev") || !strings.Contains(s, "-size -5M") {
		t.Fatalf("script: %s", s)
	}
	out, err := exec.Command("sh", "-c", strings.TrimPrefix(s, "sudo ")+" | tar -tf - | sort").CombinedOutput()
	if err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if got, want := string(out), "./.code-pantry-target\n./it's.yaml\n./manifests/ledger.yaml\n"; got != want {
		t.Errorf("kept:\n%s\nwant:\n%s", got, want)
	}
}

// mountLine keeps a mount point with spaces whole.
func TestMountLine(t *testing.T) {
	dev, fs, label, mnt, ok := mountLine("/dev/sdb1 vfat FIELD_KIT /media/admin/FIELD KIT 1")
	if !ok || dev != "/dev/sdb1" || fs != "vfat" || label != "FIELD_KIT" || mnt != "/media/admin/FIELD KIT 1" {
		t.Errorf("got %q %q %q %q %v", dev, fs, label, mnt, ok)
	}
	if _, _, _, _, ok := mountLine("detached"); ok {
		t.Error("detached parsed as a mount")
	}
}
