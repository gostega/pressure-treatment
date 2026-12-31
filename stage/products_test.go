package stage

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gostega/pressure-treatment/company"
	"github.com/gostega/pressure-treatment/target"
)

func productRepo(t *testing.T, version string) string {
	t.Helper()
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "docs"), 0o755)
	os.WriteFile(filepath.Join(dir, "README.md"), []byte("read me\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "docs", "install.md"), []byte("install\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "make.sh"), []byte("echo "+version+" > prog\n"), 0o644)
	for _, args := range [][]string{{"init", "-q"}, {"add", "-A"}, {"-c", "user.name=t", "-c", "user.email=t@example.invalid", "commit", "-qm", "x"}} {
		if out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	return dir
}

// Two products in one workspace: only their documentation, and a program for
// each built from the commit, not from what is lying in the checkout.
func TestStageAlso(t *testing.T) {
	repo := productRepo(t, "second")
	os.WriteFile(filepath.Join(repo, "make.sh"), []byte("echo uncommitted > prog\n"), 0o644)
	build := &target.Build{Run: []string{"sh", "make.sh"}, Binary: "prog", As: "second-linux"}
	o := Options{
		Target: target.Target{ID: "pair", Also: []target.Product{{ID: "second", Name: "Second", Keep: []string{"README.md", "docs"}, Build: build}}},
		Also:   map[string]Source{"second": {Repo: repo, Commit: "HEAD"}},
	}
	ws := t.TempDir()
	got, err := stageAlso(o, ws, filepath.Join(ws, "downloads"))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].ID != "second" || len(got[0].Commit) != 40 {
		t.Errorf("staged %+v", got)
	}
	files, err := hashTree(ws)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 3 || files["second/main.go"] != "" || files["second/docs/install.md"] == "" {
		t.Errorf("workspace has %v", files)
	}
	if b, _ := os.ReadFile(filepath.Join(ws, "downloads", "second-linux")); string(b) != "second\n" {
		t.Errorf("built %q, want the commit's", b)
	}
	if out, _ := exec.Command("git", "-C", repo, "worktree", "list").Output(); strings.Count(string(out), "\n") != 1 {
		t.Errorf("the build left a worktree behind:\n%s", out)
	}

	for name, also := range map[string]map[string]Source{
		"not given": nil,
		"unknown":   {"second": {Repo: repo, Commit: "HEAD"}, "third": {Repo: repo, Commit: "HEAD"}},
	} {
		o.Also = also
		if _, err := stageAlso(o, t.TempDir(), t.TempDir()); err == nil {
			t.Errorf("%s: staged", name)
		}
	}
}

// Worktrees can share one folder of runs, and pick the same id on the same day.
func TestOneStageToAFolder(t *testing.T) {
	o := Options{Repo: productRepo(t, "x"), Commit: "HEAD", RunDir: filepath.Join(t.TempDir(), "run"), Target: target.Target{ID: "x", Checkout: "x"},
		Company: company.Company{Artifacts: "documents"}}
	errs := make(chan error, 6)
	for range cap(errs) {
		go func() { _, err := Stage(o); errs <- err }()
	}
	refused := 0
	for range cap(errs) {
		if err := <-errs; err != nil && strings.Contains(err.Error(), "never reused") {
			refused++
		} else {
			t.Logf("the one that went on: %v", err)
		}
	}
	if refused != cap(errs)-1 {
		t.Fatalf("%d of %d were refused, want all but one", refused, cap(errs))
	}
}

// `make stage COMMIT=x` must not decide what a product's own Makefile calls
// its commit.
func TestBuildIgnoresTheOuterMake(t *testing.T) {
	repo := t.TempDir()
	os.WriteFile(filepath.Join(repo, "Makefile"), []byte("COMMIT := its-own\nprog:\n\techo $(COMMIT) > prog\n"), 0o644)
	for _, args := range [][]string{{"init", "-q"}, {"add", "-A"}, {"-c", "user.name=t", "-c", "user.email=t@example.invalid", "commit", "-qm", "x"}} {
		if out, err := exec.Command("git", append([]string{"-C", repo}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	sha, err := exec.Command("git", "-C", repo, "rev-parse", "HEAD").Output()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("MAKEFLAGS", " -- COMMIT=the-other-products")
	down := t.TempDir()
	if err := buildProgram(repo, strings.TrimSpace(string(sha)), &target.Build{Run: []string{"make", "prog"}, Binary: "prog", As: "prog"}, down); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(down, "prog")); string(b) != "its-own\n" {
		t.Errorf("built with %q", b)
	}
}

func TestKeepOnlyRefusesAMissingPath(t *testing.T) {
	repo := productRepo(t, "x")
	if err := keepOnly(repo, []string{"README.md", "docs/moved.md"}); err == nil {
		t.Error("a kept path that is not there was let through")
	}
}
