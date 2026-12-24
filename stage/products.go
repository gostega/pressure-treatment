package stage

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/gostega/pressure-treatment/target"
)

// stageAlso stages the target's other products, each beside the first: its
// checkout reduced to what it keeps, and its program in downloads (ADR 0016).
func stageAlso(o Options, ws, downloads string) ([]AlsoStaged, error) {
	known := map[string]bool{}
	var out []AlsoStaged
	for _, p := range o.Target.Also {
		known[p.ID] = true
		src, ok := o.Also[p.ID]
		if !ok {
			return nil, fmt.Errorf("target %s also tests %s: say where from, --also %s=<repo>@<commit>", o.Target.ID, p.ID, p.ID)
		}
		sha, err := resolveCommit(src.Repo, src.Commit)
		if err != nil {
			return nil, err
		}
		dir := filepath.Join(ws, p.ID)
		if err := archive(src.Repo, sha, dir); err != nil {
			return nil, err
		}
		if err := keepOnly(dir, p.Keep); err != nil {
			return nil, err
		}
		if err := buildProgram(src.Repo, sha, p.Build, downloads); err != nil {
			return nil, err
		}
		out = append(out, AlsoStaged{ID: p.ID, Commit: sha, Repo: absPath(src.Repo)})
	}
	for id := range o.Also {
		if !known[id] {
			return nil, fmt.Errorf("target %s has no product %q", o.Target.ID, id)
		}
	}
	return out, nil
}

// keepOnly reduces dir to the kept paths. A kept path that is not there is an
// error: the product moved it, and the adopter would be missing it unsaid.
func keepOnly(dir string, keep []string) error {
	if len(keep) == 0 {
		return nil
	}
	tmp := dir + ".keep"
	for _, k := range keep {
		to := filepath.Join(tmp, k)
		if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
			return err
		}
		if err := os.Rename(filepath.Join(dir, k), to); err != nil {
			return fmt.Errorf("keep %s: %w", k, err)
		}
	}
	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	return os.Rename(tmp, dir)
}

// buildProgram builds a product in a throwaway worktree at sha, so its version
// stamp and its bytes are that commit's whatever the checkout has in it.
func buildProgram(repo, sha string, b *target.Build, downloads string) error {
	if b == nil {
		return nil
	}
	tmp, err := os.MkdirTemp("", "pt-build-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	tree := filepath.Join(tmp, "src")
	if out, err := exec.Command("git", "-C", repo, "worktree", "add", "--quiet", "--detach", tree, sha).CombinedOutput(); err != nil {
		return fmt.Errorf("worktree of %s at %s: %w: %s", repo, sha[:12], err, out)
	}
	defer exec.Command("git", "-C", repo, "worktree", "remove", "--force", tree).Run()
	cmd := exec.Command(b.Run[0], b.Run[1:]...)
	cmd.Dir = tree
	cmd.Env = withoutMake(os.Environ())
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("build %s: %w\n%s", b.As, err, tail(out, 2000))
	}
	bin, err := os.ReadFile(filepath.Join(tree, b.Binary))
	if err != nil {
		return err
	}
	if err := os.MkdirAll(downloads, 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(downloads, b.As), bin, 0o755)
}

// withoutMake drops what `make stage COMMIT=...` hands to any make below it.
// There, a variable given on the command line overrides the product's own:
// Ubervent's program carried ITApp's commit (2026-12-24).
func withoutMake(env []string) []string {
	return slices.DeleteFunc(env, func(kv string) bool {
		name, _, _ := strings.Cut(kv, "=")
		return name == "MAKEFLAGS" || name == "MFLAGS" || name == "MAKEOVERRIDES" || name == "MAKELEVEL"
	})
}

func tail(b []byte, n int) []byte {
	if len(b) > n {
		return b[len(b)-n:]
	}
	return b
}
