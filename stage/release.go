package stage

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/gostega/pressure-treatment/target"
)

// Release is the release a run was staged from, as the manifest and the
// run record carry it: the tag, and each asset's sha256 (ADR 0009).
type Release struct {
	Repo   string            `json:"repo"`
	Tag    string            `json:"tag"`
	Dir    string            `json:"dir"`
	Assets map[string]string `json:"assets"` // file name -> sha256:<hex>
}

// ReleaseCache is where downloaded release assets are kept, one directory
// per repository and tag. Assets of a published tag do not change, so a
// cached file is reused once its digest has matched.
func ReleaseCache(r target.Release, tag string) (string, error) {
	base := os.Getenv("PT_CACHE")
	if base == "" {
		c, err := os.UserCacheDir()
		if err != nil {
			return "", err
		}
		base = filepath.Join(c, "pressure-treatment")
	}
	return filepath.Join(base, "releases", strings.ReplaceAll(r.Repo, "/", "_"), tag), nil
}

// releaseDigests asks GitHub for the release's assets: every asset's name,
// with its published digest or "" when the release publishes none for it.
// An asset the release does not have is absent (issue #13).
var releaseDigests = func(repo, tag string) (map[string]string, error) {
	out, err := exec.Command("gh", "release", "view", tag, "-R", repo, "--json", "assets").Output()
	if err != nil {
		return nil, fmt.Errorf("gh release view %s -R %s: %w", tag, repo, err)
	}
	var v struct {
		Assets []struct{ Name, Digest string } `json:"assets"`
	}
	if err := json.Unmarshal(out, &v); err != nil {
		return nil, err
	}
	d := map[string]string{}
	for _, a := range v.Assets {
		d[a.Name] = a.Digest
	}
	return d, nil
}

var releaseDownload = func(repo, tag, name, dir string) error {
	cmd := exec.Command("gh", "release", "download", tag, "-R", repo, "-p", name, "-D", dir, "--clobber")
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("gh release download %s %s: %w: %s", tag, name, err, strings.TrimSpace(string(out)))
	}
	return nil
}

// stageRelease fetches the release's assets into the cache if they are not
// there, checks each against the published digest, and copies them into
// dst read-only-ish (0644: a download is not executable until its owner
// makes it so).
func stageRelease(r target.Release, tag, dst string) (Release, error) {
	rel := Release{Repo: r.Repo, Tag: tag, Dir: r.Dir, Assets: map[string]string{}}
	cache, err := ReleaseCache(r, tag)
	if err != nil {
		return rel, err
	}
	if err := os.MkdirAll(cache, 0o755); err != nil {
		return rel, err
	}
	want, err := releaseDigests(r.Repo, tag)
	if err != nil {
		return rel, err
	}
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return rel, err
	}
	for _, name := range r.AssetNames(tag) {
		// No published digest means nothing to check the bytes against, and
		// one of these assets is a binary the operator's machine will run.
		digest, ok := want[name]
		if !ok {
			return rel, fmt.Errorf("release asset %s: %s %s has no asset by that name", name, r.Repo, tag)
		}
		if digest == "" {
			return rel, fmt.Errorf("release asset %s: %s %s publishes no digest for it, so it cannot be verified", name, r.Repo, tag)
		}
		p := filepath.Join(cache, name)
		got, err := fileDigest(p)
		if err != nil || got != want[name] {
			if err := releaseDownload(r.Repo, tag, name, cache); err != nil {
				return rel, err
			}
			if got, err = fileDigest(p); err != nil {
				return rel, err
			}
		}
		if got != want[name] {
			return rel, fmt.Errorf("release asset %s: digest %s, the release publishes %s", name, got, want[name])
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return rel, err
		}
		if err := os.WriteFile(filepath.Join(dst, name), b, 0o644); err != nil {
			return rel, err
		}
		rel.Assets[name] = got
	}
	return rel, nil
}

// CheckDigest refuses a file whose sha256 is not want (sha256:<hex>, as
// stage.json records it): pt record re-checks the cached release binary
// before starting it, since the cache can change after staging (issue #12).
func CheckDigest(p, want string) error {
	if want == "" {
		return fmt.Errorf("%s: stage.json records no digest for it", filepath.Base(p))
	}
	got, err := fileDigest(p)
	if err != nil {
		return err
	}
	if got != want {
		return fmt.Errorf("%s is %s, not the %s it was staged with", p, got, want)
	}
	return nil
}

func fileDigest(p string) (string, error) {
	b, err := os.ReadFile(p)
	if err != nil {
		return "", err
	}
	h := sha256.Sum256(b)
	return "sha256:" + hex.EncodeToString(h[:]), nil
}

// isTag reports whether name is a tag in repo pointing at sha.
func isTag(repo, name, sha string) bool {
	out, err := exec.Command("git", "-C", repo, "rev-parse", "--verify", "refs/tags/"+name+"^{commit}").Output()
	return err == nil && strings.TrimSpace(string(out)) == sha
}
