// pt is the pressure-treatment runner.
//
//	pt stage  --persona personas/X.yaml --company companies/Y --target T --repo ../T --commit C --supaverse ../supaverse --run runs/ID [--backend local|sprite|container|vm]
//	pt run    --run runs/ID [--backend local|sprite|container|vm] [--budget-usd N] [--model M] [--keep] [--preflight]
//	pt check  --run runs/ID --supaverse ../supaverse
//	pt score  --run runs/ID --supaverse ../supaverse [--harness REPO]
//	pt record --run runs/ID --supaverse ../supaverse [--harness REPO] [--no-score] [--force] [--notes "..."]
//
// A target is the product under test, targets/<id>/target.yaml (ADR 0007).
// `--blast-radius REPO` is shorthand for `--target blast-radius --repo REPO`.
//
// stage builds the workspace and prompt; run runs the adopter; check audits
// the transcript and looks for answer-key leaks; score runs the target's
// scorer over the adopter's work; record does check, score when possible,
// and writes record.json plus a copy of the adopter's deliverables.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"time"

	"github.com/gostega/pressure-treatment/company"
	"github.com/gostega/pressure-treatment/instance"
	"github.com/gostega/pressure-treatment/leak"
	"github.com/gostega/pressure-treatment/persona"
	"github.com/gostega/pressure-treatment/prompt"
	"github.com/gostega/pressure-treatment/record"
	"github.com/gostega/pressure-treatment/runner"
	"github.com/gostega/pressure-treatment/score"
	"github.com/gostega/pressure-treatment/stage"
	"github.com/gostega/pressure-treatment/target"
	"github.com/gostega/pressure-treatment/transcript"
	"github.com/gostega/pressure-treatment/verify"
)

func main() {
	instance.RunChildIfAsked()
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "stage":
		err = cmdStage(os.Args[2:])
	case "run":
		err = cmdRun(os.Args[2:])
	case "check":
		err = cmdCheck(os.Args[2:])
	case "score":
		err = cmdScore(os.Args[2:])
	case "record":
		err = cmdRecord(os.Args[2:])
	case "-h", "--help", "help":
		usage()
	default:
		usage()
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "pt:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprint(os.Stderr, `usage: pt <stage|run|check|score|record> [flags]

  stage   --persona F --company DIR --target ID --repo REPO --commit C --supaverse REPO --run DIR [--also ID=REPO@C]... [--backend local|sprite|container|vm]
          (--blast-radius REPO is --target blast-radius --repo REPO)
  run     --run DIR [--backend local|sprite|container|vm] [--budget-usd N] [--model M] [--keep] [--preflight]
  check   --run DIR --supaverse REPO
  score   --run DIR --supaverse REPO [--harness REPO]
  record  --run DIR --supaverse REPO [--harness REPO] [--no-score] [--force] [--notes S]
`)
}

// root is the repo root, for templates/.
func root() string {
	dir, _ := os.Getwd()
	for i := 0; i < 6; i++ {
		if _, err := os.Stat(filepath.Join(dir, "templates", "run-record.schema.json")); err == nil {
			return dir
		}
		dir = filepath.Dir(dir)
	}
	return "."
}

func cmdStage(args []string) error {
	fs := flag.NewFlagSet("stage", flag.ExitOnError)
	personaPath := fs.String("persona", "", "persona file")
	companyDir := fs.String("company", "", "company directory")
	targetID := fs.String("target", "", "target id: targets/<id>/target.yaml")
	repo := fs.String("repo", "", "the target's git checkout")
	br := fs.String("blast-radius", "", "shorthand for --target blast-radius --repo REPO")
	commit := fs.String("commit", "", "the target's commit-ish")
	sv := fs.String("supaverse", "", "supaverse checkout")
	runDir := fs.String("run", "", "run directory to create")
	backend := fs.String("backend", "local", "backend the prompt's paths are rendered for")
	also := map[string]stage.Source{}
	fs.Func("also", "another product of the target's, id=repo@commit; repeatable", func(s string) error {
		id, from, ok := strings.Cut(s, "=")
		at := strings.LastIndex(from, "@")
		if !ok || id == "" || at < 1 || at == len(from)-1 {
			return fmt.Errorf("want id=repo@commit")
		}
		also[id] = stage.Source{Repo: from[:at], Commit: from[at+1:]}
		return nil
	})
	fs.Parse(args)
	if *br != "" {
		if *targetID != "" && *targetID != "blast-radius" || *repo != "" {
			return fmt.Errorf("stage: --blast-radius is shorthand for --target blast-radius --repo; give one or the other")
		}
		*targetID, *repo = "blast-radius", *br
	}
	if *personaPath == "" || *companyDir == "" || *targetID == "" || *runDir == "" {
		return fmt.Errorf("stage: --persona, --company, --target and --run are required")
	}
	tg, err := target.LoadID(root(), *targetID)
	if err != nil {
		return err
	}
	if err := baselineBackend(tg, *backend); err != nil {
		return err
	}
	if tg.Baseline {
		// The desk is this repository's, so the commit under test is too.
		if *repo != "" || *commit != "" {
			return fmt.Errorf("stage: target %s is a baseline and has no product: leave out --repo and --commit", tg.ID)
		}
		*repo, *commit = root(), "HEAD"
		if err := deskCommitted(*repo); err != nil {
			return err
		}
	} else if *repo == "" || *commit == "" {
		return fmt.Errorf("stage: --repo and --commit are required (and --supaverse for a company with a bundle)")
	}
	p, err := persona.Load(*personaPath)
	if err != nil {
		return err
	}
	c, err := company.Load(filepath.Join(*companyDir, "company.yaml"))
	if err != nil {
		return err
	}
	if c.HasBundle() && *sv == "" {
		return fmt.Errorf("stage: company %s has a bundle; --supaverse is required", c.ID)
	}
	abs, err := filepath.Abs(*runDir)
	if err != nil {
		return err
	}
	m, err := stage.Stage(stage.Options{
		RunID: filepath.Base(abs), Persona: p, Company: c,
		Target: tg, Repo: *repo, Commit: *commit, Supaverse: *sv, RunDir: abs, Also: also,
		CompanyDir: outsideRepo(*companyDir), PersonaFile: outsideRepo(*personaPath),
	})
	if err != nil {
		return err
	}
	showing, err := c.KeyShowing()
	if err != nil {
		return err
	}
	for _, s := range showing {
		fmt.Printf("  in the answers and in the documents too, word for word: %q\n", s)
	}
	switch {
	case *backend == "container" && tg.Container == nil:
		return fmt.Errorf("stage: target %s declares no container", tg.ID)
	case *backend == "vm" && tg.VM == nil:
		return fmt.Errorf("stage: target %s declares no vm", tg.ID)
	}
	ws := adopterWorkspace(*backend, abs, m.Workspace)
	tmpl := "adopter-prompt.md"
	if tg.Baseline {
		tmpl = "baseline-prompt.md"
	}
	path, err := prompt.Write(abs, filepath.Join(root(), "templates", tmpl), p, c, tg, m, ws)
	if err != nil {
		return err
	}
	fmt.Printf("staged %s\n  %s %s (redacted: %d paths)\n  company %s (%s artifacts)\n  workspace %s\n  prompt %s\n",
		m.RunID, tg.ID, m.TargetCommit[:12], len(m.Redactions), c.ID, c.Artifacts, m.Workspace, path)
	return nil
}

// baselineBackend refuses to run a baseline anywhere but on the vm: its desk is
// put there by the vm's prepare step, and there is none on the others.
func baselineBackend(tg target.Target, backend string) error {
	if tg.Baseline && backend != "vm" {
		return fmt.Errorf("target %s is a baseline: its desk exists only on the vm, so pass --backend vm (not %s)", tg.ID, backend)
	}
	return nil
}

// deskCommitted refuses a baseline staged from files no commit has: the record
// names this repository's commit as what the desk was.
func deskCommitted(repo string) error {
	out, err := exec.Command("git", "-C", repo, "status", "--porcelain", "--", "targets", "templates").Output()
	if err != nil {
		return fmt.Errorf("git status in %s: %w", repo, err)
	}
	if len(out) > 0 {
		return fmt.Errorf("commit these first, the record names the commit the desk was at:\n%s", out)
	}
	return nil
}

// deskAsStaged refuses to run a baseline on a desk other than the one its
// manifest names: the vm takes the files as they are now.
func deskAsStaged(repo, commit string) error {
	if err := deskCommitted(repo); err != nil {
		return err
	}
	out, err := exec.Command("git", "-C", repo, "diff", "--name-only", commit, "--", "targets").Output()
	if err != nil {
		return fmt.Errorf("git diff %s in %s: %w", commit, repo, err)
	}
	if len(out) > 0 {
		return fmt.Errorf("run: staged at %.12s and these have changed since, so stage it again:\n%s", commit, out)
	}
	return nil
}

// outsideRepo is the absolute path of a company or persona that is not in
// companies/ or personas/, such as one whose papers or answers are not for
// publishing (ADR 0018), and "" for one that is found there by its id.
func outsideRepo(p string) string {
	abs, err := filepath.Abs(p)
	if err != nil {
		return p
	}
	top, _ := filepath.Abs(root())
	if d := filepath.Dir(abs); d == filepath.Join(top, "companies") || d == filepath.Join(top, "personas") {
		return ""
	}
	return abs
}

func personaPath(m stage.Manifest) string {
	if m.PersonaFile != "" {
		return m.PersonaFile
	}
	return filepath.Join(root(), "personas", m.Persona+".yaml")
}

func companyPath(m stage.Manifest) string {
	if m.CompanyDir != "" {
		return filepath.Join(m.CompanyDir, "company.yaml")
	}
	return filepath.Join(root(), "companies", m.Company, "company.yaml")
}

func cmdRun(args []string) error {
	fs := flag.NewFlagSet("run", flag.ExitOnError)
	runDir := fs.String("run", "", "run directory")
	backend := fs.String("backend", "local", "local, sprite, container or vm")
	budget := fs.Float64("budget-usd", 30, "hard cost cap for the session")
	model := fs.String("model", "", "model override")
	keep := fs.Bool("keep", false, "sprite, vm: keep the machine afterwards")
	preflight := fs.Bool("preflight", false, "vm: bring the box up, prove the gate, copy the workspace in and back; no adopter, no token")
	fs.Parse(args)
	if *runDir == "" {
		return fmt.Errorf("run: --run is required")
	}
	abs, _ := filepath.Abs(*runDir)
	m, err := stage.ReadManifest(abs)
	if err != nil {
		return fmt.Errorf("not staged: %w", err)
	}
	p, err := persona.Load(personaPath(m))
	if err != nil {
		return err
	}
	tg, err := target.LoadID(root(), m.Target)
	if err != nil {
		return err
	}
	if err := baselineBackend(tg, *backend); err != nil {
		return err
	}
	if tg.Baseline {
		if err := deskAsStaged(root(), m.TargetCommit); err != nil {
			return err
		}
	}
	var b runner.Backend
	switch *backend {
	case "local":
		b = runner.Local{}
	case "sprite":
		b = runner.Sprite{}
	case "container":
		if tg.Container == nil {
			return fmt.Errorf("target %s declares no container", tg.ID)
		}
		b = runner.Container{Spec: *tg.Container, TargetDir: tg.Dir}
	case "vm":
		if tg.VM == nil {
			return fmt.Errorf("target %s declares no vm", tg.ID)
		}
		c, err := company.Load(companyPath(m))
		if err != nil {
			return err
		}
		v := runner.VM{Spec: *tg.VM, TargetID: tg.ID, TargetDir: tg.Dir, CompanyID: m.Company, Behind: c.BehindDir(), Collect: tg.VM.Collect}
		if tg.Instance != nil && tg.Instance.Database != "" {
			v.Collect = append(v.Collect, tg.Instance.Database)
		}
		b = v
	default:
		return fmt.Errorf("unknown backend %q", *backend)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	fmt.Printf("running %s on %s, budget %d tool calls\n", m.RunID, b.Name(), p.ActionBudget)
	res, err := b.Run(ctx, runner.Options{
		RunDir: abs, Workspace: m.Workspace, PromptPath: filepath.Join(abs, "prompt.md"),
		ActionBudget: p.ActionBudget, BudgetUSD: *budget, Model: *model, Keep: *keep, Preflight: *preflight,
	})
	if *preflight {
		return err
	}
	fmt.Printf("stopped: %s after %d tool calls, %.0f min, $%.2f\n", res.Stopped, res.ToolCalls, res.Finished.Sub(res.Started).Minutes(), res.CostUSD)
	return err
}

// staged is a run as pt stage left it.
type staged struct {
	dir     string
	m       stage.Manifest
	company company.Company
	target  target.Target
}

func loadRun(runDir string) (staged, error) {
	var r staged
	r.dir, _ = filepath.Abs(runDir)
	m, err := stage.ReadManifest(r.dir)
	if err != nil {
		return r, fmt.Errorf("not staged: %w", err)
	}
	// A committed run's manifest names the host it was staged on (written as
	// /home/user for the public repo). The workspace is always
	// <run>/workspace, so use that when the recorded path is not there:
	// re-recording such a run once wiped its adopter/ copy.
	if _, err := os.Stat(m.Workspace); err != nil {
		if local := filepath.Join(r.dir, "workspace"); local != m.Workspace {
			if _, err := os.Stat(local); err == nil {
				m.Workspace = local
			}
		}
	}
	r.m = m
	if r.company, err = company.Load(companyPath(m)); err != nil {
		return r, err
	}
	if r.target, err = target.LoadID(root(), m.Target); err != nil {
		return r, err
	}
	dir, err := filepath.Abs(r.company.Dir)
	if err != nil {
		return r, err
	}
	r.target = r.target.WithCompany(dir)
	return r, nil
}

// checkout is the target's checkout as the adopter saw it.
func (r staged) checkout() string { return filepath.Join(r.m.Workspace, r.target.Checkout) }

// workDir is the adopter's directory the scorer reads: the register
// directory verification found, or out/ for a target without a marker.
func (r staged) workDir(v verify.Result) string {
	if v.RegistersDir != "" {
		return filepath.Join(r.m.Workspace, v.RegistersDir)
	}
	if r.target.RegistersMarker == "" {
		return filepath.Join(r.m.Workspace, "out")
	}
	return ""
}

// adopterWorkspace is where the adopter sees the workspace on a backend:
// the prompt names it and the transcript's paths are under it.
func adopterWorkspace(backend, runDir, local string) string {
	switch backend {
	case "sprite":
		return runner.RemoteWorkspace(runDir)
	case "container", "vm":
		return runner.ContainerWorkspace
	}
	return local
}

func check(run staged, supaverse string) (*transcript.Transcript, transcript.Audit, leak.Report, error) {
	var t *transcript.Transcript
	var a transcript.Audit
	abs, m, tg := run.dir, run.m, run.target
	tp := filepath.Join(abs, "transcript.jsonl")
	if _, err := os.Stat(tp); err == nil {
		t, err = transcript.Parse(tp)
		if err != nil {
			return nil, a, leak.Report{}, err
		}
		// Everything of ours but the workspace: this repo (the run directory
		// included), supaverse, and wherever the target was staged from
		// (manifests from before ADR 0007 do not say: the sibling checkout).
		repo := m.TargetRepo
		if repo == "" {
			repo = filepath.Join(filepath.Dir(root()), tg.Checkout)
		}
		forbidden := []string{root(), filepath.Clean(supaverse), repo}
		if m.CompanyDir != "" {
			forbidden = append(forbidden, m.CompanyDir)
		}
		for _, p := range m.Also {
			forbidden = append(forbidden, p.Repo)
		}
		// The transcript names paths as the adopter saw them: on the
		// container and vm backends the workspace is /work, on the sprite
		// its remote copy. Audit against that tree, source included.
		ws := m.Workspace
		if res, err := runner.ReadResult(abs); err == nil {
			ws = adopterWorkspace(res.Backend, abs, m.Workspace)
		}
		src := transcript.Source{Dir: filepath.Join(ws, tg.Checkout, tg.Source.Dir), Rel: tg.Source.Dir, Ext: tg.Source.Ext}
		if tg.Baseline {
			src = transcript.Source{Dir: tg.Source.Dir, Rel: strings.TrimPrefix(tg.Source.Dir, "/")}
		}
		a = t.Audit(src, ws, forbidden, tg.Prompt.OutsideRoots)
	}
	var keyFiles []string
	if run.company.HasBundle() {
		bundleKey, err := leak.AnswerKey(run.company.BundlePath(supaverse))
		if err != nil {
			return t, a, leak.Report{}, err
		}
		keyFiles = bundleKey
	}
	own, err := run.company.KeyFiles()
	if err != nil {
		return t, a, leak.Report{}, err
	}
	keyFiles = append(keyFiles, own...)
	for _, k := range tg.AnswerKey {
		keyFiles = append(keyFiles, filepath.Join(tg.Dir, k))
	}
	if len(keyFiles) == 0 {
		return t, a, leak.NoBundle(), nil
	}
	checkout := tg.Checkout
	if tg.Baseline {
		checkout = "" // nothing was checked out
	}
	r, err := leak.Check(keyFiles, m.Workspace, checkout, filepath.Join(abs, "prompt.md"), tp, m.Files)
	return t, a, r, err
}

func printCheck(w io.Writer, a transcript.Audit, r leak.Report) {
	fmt.Fprintf(w, "audit: %d tool calls (%d shell commands), %d failed, %d source reads, %d escapes\n", a.ToolCalls, a.ShellCommands, a.Failed, len(a.SourceReads), len(a.Escapes))
	for _, s := range a.SourceReads {
		fmt.Fprintf(w, "  source read: %s\n", s)
	}
	for _, s := range a.Escapes {
		fmt.Fprintf(w, "  escape: %s\n", s)
	}
	if r.NotApplicable != "" {
		fmt.Fprintf(w, "leak: not applicable: %s\n", r.NotApplicable)
		return
	}
	fmt.Fprintf(w, "leak: %d secret tokens (%d excluded as visible), %d hits, %d staged inputs modified\n", r.Secrets, r.Visible, len(r.Hits), len(r.Modified))
	for _, h := range r.Hits {
		fmt.Fprintf(w, "  %s:%d  %s  … %s …\n", h.File, h.Line, h.Token, h.Context)
	}
	for _, mod := range r.Modified {
		fmt.Fprintf(w, "  modified input: %s\n", mod)
	}
}

func cmdCheck(args []string) error {
	fs := flag.NewFlagSet("check", flag.ExitOnError)
	runDir := fs.String("run", "", "run directory")
	sv := fs.String("supaverse", "", "supaverse checkout")
	fs.Parse(args)
	if *runDir == "" {
		return fmt.Errorf("check: --run is required")
	}
	run, err := loadRun(*runDir)
	if err != nil {
		return err
	}
	if run.company.HasBundle() && *sv == "" {
		return fmt.Errorf("check: company %s has a bundle; --supaverse is required", run.company.ID)
	}
	_, a, r, err := check(run, *sv)
	if err != nil {
		return err
	}
	printCheck(os.Stdout, a, r)
	if len(r.Hits) > 0 || len(a.SourceReads) > 0 || len(a.Escapes) > 0 {
		return fmt.Errorf("review needed")
	}
	return nil
}

func cmdScore(args []string) error {
	fs := flag.NewFlagSet("score", flag.ExitOnError)
	runDir := fs.String("run", "", "run directory")
	sv := fs.String("supaverse", "", "supaverse checkout")
	h := harnessFlag(fs)
	fs.Parse(args)
	if *runDir == "" {
		return fmt.Errorf("score: --run is required")
	}
	run, err := loadRun(*runDir)
	if err != nil {
		return err
	}
	if run.company.HasBundle() && *sv == "" {
		return fmt.Errorf("score: company %s has a bundle; --supaverse is required", run.company.ID)
	}
	v := verify.Verify(run.target, run.m.Workspace, nil, time.Time{})
	work := run.workDir(v)
	if work == "" {
		return fmt.Errorf("no register directory under out/; nothing to score")
	}
	s, err := score.Run(run.dir, run.target, h.get(run), bundleOf(run.company, *sv), work, run.m.Workspace, run.m.TargetRepo)
	if err != nil {
		return err
	}
	b, _ := json.MarshalIndent(s, "", "  ")
	fmt.Println(string(b))
	return nil
}

// supaverseCommit returns the manifest's pinned supaverse commit as a full
// sha, resolving it in the checkout for manifests staged before the pin was
// recorded that way.
func supaverseCommit(m stage.Manifest, supaverse string) (string, error) {
	if len(m.SupaverseCommit) == 40 {
		return m.SupaverseCommit, nil
	}
	out, err := exec.Command("git", "-C", supaverse, "rev-parse", "--verify", m.SupaverseCommit+"^{commit}").Output()
	if err != nil {
		return "", fmt.Errorf("resolve supaverse %s: %w", m.SupaverseCommit, err)
	}
	return strings.TrimSpace(string(out)), nil
}

func cmdRecord(args []string) error {
	fs := flag.NewFlagSet("record", flag.ExitOnError)
	runDir := fs.String("run", "", "run directory")
	sv := fs.String("supaverse", "", "supaverse checkout")
	h := harnessFlag(fs)
	noScore := fs.Bool("no-score", false, "skip scoring")
	force := fs.Bool("force", false, "copy the adopter's deliverables into adopter/ even when the audit or leak check needs review")
	notes := fs.String("notes", "", "operator notes")
	fs.Parse(args)
	if *runDir == "" {
		return fmt.Errorf("record: --run is required")
	}
	run, err := loadRun(*runDir)
	if err != nil {
		return err
	}
	if run.company.HasBundle() && *sv == "" {
		return fmt.Errorf("record: company %s has a bundle; --supaverse is required", run.company.ID)
	}
	abs, m, c := run.dir, run.m, run.company
	p, err := persona.Load(personaPath(m))
	if err != nil {
		return err
	}
	res, err := runner.ReadResult(abs)
	if err != nil {
		return fmt.Errorf("no run.json; has the run finished? %w", err)
	}
	t, a, lk, err := check(run, *sv)
	if err != nil {
		return err
	}
	var inst *instance.Report
	if run.target.Instance != nil {
		scratch, err := os.MkdirTemp("", "pt-instance-")
		if err != nil {
			return err
		}
		defer os.RemoveAll(scratch)
		cache := ""
		if m.Release != nil && run.target.Release != nil {
			if cache, err = stage.ReleaseCache(*run.target.Release, m.Release.Tag); err != nil {
				return err
			}
		}
		// {out} for the checker: cleared first, so a file a failed check did
		// not rewrite is never read as this record's.
		out := filepath.Join(abs, "score", "instance")
		if err := os.RemoveAll(out); err != nil {
			return err
		}
		if err := os.MkdirAll(out, 0o755); err != nil {
			return err
		}
		found := ""
		if res, err := runner.ReadResult(abs); err == nil && res.Backend == "vm" {
			found = runner.FoundDir(abs)
		}
		bin := instance.Binary(run.target, run.checkout(), cache)
		var ir instance.Report
		if asset, ok := instance.ReleaseAsset(run.target); ok {
			want := ""
			if m.Release != nil {
				want = m.Release.Assets[asset]
			}
			if err := stage.CheckDigest(bin, want); err != nil {
				ir = instance.Report{Error: "the release binary was not started: " + err.Error()}
			}
		}
		if ir.Error == "" {
			ir = instance.Check(run.target, m.Workspace, bin, scratch, out, found)
		}
		inst = &ir
		if ir.Error != "" {
			fmt.Printf("instance: %s\n", ir.Error)
		}
	}
	v := verify.VerifyWith(run.target, m.Workspace, t, res.Started, inst)
	var s *score.Scores
	scoreErr := ""
	if work := run.workDir(v); !*noScore && work != "" {
		s, err = score.Run(abs, run.target, h.get(run), bundleOf(c, *sv), work, m.Workspace, m.TargetRepo)
		if err != nil {
			if !errors.Is(err, score.ErrNoScorer) {
				scoreErr = err.Error()
			}
			s = nil
		}
	}
	svSha := ""
	if c.HasBundle() {
		if svSha, err = supaverseCommit(m, *sv); err != nil {
			return err
		}
	}
	r := record.Record{
		RunID: m.RunID, Persona: m.Persona,
		Company: record.Company{ID: c.ID, World: c.World, Seed: c.Seed, Supaverse: c.SupaverseVersion, SupaverseCommit: svSha, Artifacts: string(c.Artifacts)},
		Target:  recordTarget(m), Redactions: m.Redactions, ArtifactDegradations: m.ArtifactDegradations,
		Backend: res.Backend, Enforcement: res.Enforcement, Home: res.Home, Model: modelOf(t),
		Started: res.Started, Finished: res.Finished,
		WallMinutes: float64(int(res.Finished.Sub(res.Started).Minutes()*10)) / 10,
		ToolCalls:   res.ToolCalls, ActionBudget: p.ActionBudget, Stopped: res.Stopped, CostUSD: res.CostUSD,
		Stages: v.Stages, FurthestStage: v.Furthest, ClaimedStage: v.Claimed, BacktestPassedForAdopter: v.BacktestPass,
		ToleranceWrittenAt: v.ToleranceWrittenAt, FirstBacktestAt: v.FirstBacktestAt, ToleranceRewritten: v.ToleranceRewrittenAfterBacktest,
		ScoreError: scoreErr, Audit: a, Leak: lk, IssuesDrafted: v.IssuesDrafted, DraftsGarbled: v.DraftsGarbled, Notes: *notes,
	}
	if s != nil {
		r.Score, r.ScoreWorld = s.Adopter, s.World
	}
	path, err := record.Write(abs, filepath.Join(root(), "templates", "run-record.schema.json"), r)
	if err != nil {
		return err
	}
	review := len(lk.Hits) > 0 || len(a.SourceReads) > 0 || len(a.Escapes) > 0
	if review && !*force {
		fmt.Println("adopter/ not copied: the audit or leak check needs review first; re-run with --force once reviewed")
	} else if err := copyDeliverables(m.Workspace, abs); err != nil {
		return err
	}
	printCheck(os.Stdout, a, lk)
	if scoreErr != "" {
		fmt.Printf("score: %s\n", scoreErr)
	}
	fmt.Printf("stages: furthest %d; claimed %q\n", v.Furthest, v.Claimed)
	for i, n := range v.Names() {
		st := v.Stages[n]
		mark := " "
		if st.Reached {
			mark = "x"
		}
		min := ""
		if st.Minutes != nil {
			min = fmt.Sprintf("%6.1f min", *st.Minutes)
		}
		fmt.Printf("  [%s] %d %-24s %s  %s\n", mark, i, n, min, st.Evidence)
	}
	if n := len(v.DraftsGarbled); n > 0 {
		fmt.Printf("issues: %d of %d drafts are garbled (no bug or feature request under Kind); read them against the transcript before filing: %s\n", n, len(v.IssuesDrafted), strings.Join(v.DraftsGarbled, ", "))
	}
	fmt.Printf("wrote %s\n", path)
	if review {
		fmt.Println("review needed: set `invalidated` in the record by hand if a hit is real")
	}
	return nil
}

// harness is the target checkout the scorer runs against: the staged one
// unless overridden, so the harness version matches the commit under test.
// --blast-radius is kept as an alias from before ADR 0007.
type harness struct{ flag, alias *string }

func harnessFlag(fs *flag.FlagSet) harness {
	return harness{
		flag:  fs.String("harness", "", "checkout to score with; default the staged checkout, which is the commit under test"),
		alias: fs.String("blast-radius", "", "alias for --harness"),
	}
}

func (h harness) get(run staged) string {
	if *h.flag != "" {
		return *h.flag
	}
	if *h.alias != "" {
		return *h.alias
	}
	return run.checkout()
}

func modelOf(t *transcript.Transcript) string {
	if t == nil {
		return ""
	}
	return t.Model
}

// copyDeliverables copies the adopter's report, log and issue drafts to
// <run>/adopter/, which is what gets committed; the workspace does not.
func copyDeliverables(workspace, runDir string) error {
	out := filepath.Join(workspace, "out")
	dst := filepath.Join(runDir, "adopter")
	if err := os.RemoveAll(dst); err != nil {
		return err
	}
	return filepath.Walk(out, func(p string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(out, p)
		if rel == "ISSUE_TEMPLATE.md" || strings.HasPrefix(rel, "registers") {
			if !strings.HasSuffix(rel, ".json") {
				return nil
			}
		}
		if strings.Contains(rel, "__pycache__") {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		return os.WriteFile(target, b, 0o644)
	})
}

// bundleOf is the scorer's {bundle}: empty for a company without one.
func bundleOf(c company.Company, supaverse string) string {
	if !c.HasBundle() {
		return ""
	}
	return c.BundlePath(supaverse)
}

func recordTarget(m stage.Manifest) *record.Target {
	t := &record.Target{ID: m.Target, Commit: m.TargetCommit}
	if r := m.Release; r != nil {
		t.Release = &record.Release{Repo: r.Repo, Tag: r.Tag, Assets: r.Assets}
	}
	for _, p := range m.Also {
		if t.Also == nil {
			t.Also = map[string]string{}
		}
		t.Also[p.ID] = p.Commit
	}
	return t
}
