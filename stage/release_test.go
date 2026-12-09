package stage

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gostega/pressure-treatment/target"
)

func TestStageRelease(t *testing.T) {
	t.Setenv("PT_CACHE", t.TempDir())
	payload := []byte("a binary")
	digest, _ := func() (string, error) {
		p := filepath.Join(t.TempDir(), "x")
		os.WriteFile(p, payload, 0o644)
		return fileDigest(p)
	}()
	downloads := 0
	oldD, oldL := releaseDigests, releaseDownload
	defer func() { releaseDigests, releaseDownload = oldD, oldL }()
	published := map[string]string{"app-linux": digest, "reporters-v1.0.0.zip": digest}
	releaseDigests = func(repo, tag string) (map[string]string, error) { return published, nil }
	releaseDownload = func(repo, tag, name, dir string) error {
		downloads++
		return os.WriteFile(filepath.Join(dir, name), payload, 0o644)
	}
	r := target.Release{Repo: "o/app", Assets: []string{"app-linux", "reporters-{tag}.zip"}, Dir: "downloads"}
	dst := filepath.Join(t.TempDir(), "downloads")
	rel, err := stageRelease(r, "v1.0.0", dst)
	if err != nil {
		t.Fatal(err)
	}
	if rel.Assets["app-linux"] != digest || rel.Assets["reporters-v1.0.0.zip"] == "" {
		t.Errorf("assets = %v", rel.Assets)
	}
	if fi, err := os.Stat(filepath.Join(dst, "app-linux")); err != nil || fi.Mode().Perm() != 0o644 {
		t.Errorf("staged asset: %v %v", fi, err)
	}
	// Cached and matching: no second download.
	if _, err := stageRelease(r, "v1.0.0", t.TempDir()); err != nil || downloads != 2 {
		t.Errorf("second stage: err %v, downloads %d (want 2, both cached)", err, downloads)
	}
	// A published digest the bytes do not match is refused.
	published = map[string]string{"app-linux": "sha256:00", "reporters-v1.0.0.zip": digest}
	if _, err := stageRelease(r, "v1.0.0", t.TempDir()); err == nil || !strings.Contains(err.Error(), "digest") {
		t.Errorf("mismatch: err = %v", err)
	}
	// An asset the release publishes no digest for is refused, cached or not.
	published = map[string]string{"app-linux": digest, "reporters-v1.0.0.zip": ""}
	if _, err := stageRelease(r, "v1.0.0", t.TempDir()); err == nil || !strings.Contains(err.Error(), "no digest") {
		t.Errorf("unpublished digest: err = %v", err)
	}
	// An asset the release does not have says so, not "no digest" (issue #13).
	published = map[string]string{"app-linux": digest}
	if _, err := stageRelease(r, "v1.0.0", t.TempDir()); err == nil || !strings.Contains(err.Error(), "no asset by that name") {
		t.Errorf("missing asset: err = %v", err)
	}
}

func TestIsTag(t *testing.T) {
	dir := t.TempDir()
	run := func(args ...string) string {
		out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	run("init", "-q")
	run("-c", "user.name=t", "-c", "user.email=t@example.invalid", "commit", "-q", "--allow-empty", "-m", "one")
	run("tag", "v1.0.0")
	sha := run("rev-parse", "HEAD")
	if !isTag(dir, "v1.0.0", sha) {
		t.Error("v1.0.0 is a tag at HEAD")
	}
	if isTag(dir, "HEAD", sha) || isTag(dir, sha, sha) {
		t.Error("HEAD and a bare sha are not tags")
	}
}

// The cached release binary is re-checked against stage.json before the
// instance starts it (issue #12).
func TestCheckDigest(t *testing.T) {
	p := filepath.Join(t.TempDir(), "bin")
	os.WriteFile(p, []byte("release"), 0o755)
	want, _ := fileDigest(p)
	if err := CheckDigest(p, want); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(p, []byte("changed"), 0o755)
	if err := CheckDigest(p, want); err == nil {
		t.Error("a changed binary passed")
	}
	if err := CheckDigest(p, ""); err == nil {
		t.Error("no recorded digest passed")
	}
}
