# AGENTS.md — pressure-treatment

pressure-treatment is **a field test for any product with a README**: an
agent who works at a fictional company, with only what an employee would
have, sets the product up from its README and writes up what broke. It tests
whether the written path works for someone who didn't write it.
blast-radius is the first target (`targets/blast-radius/`, ADR 0007); surfactor
is the second (`targets/surfactor/`, ADR 0009), with a light route
(`targets/surfactor-board/`, ADR 0010) and a vm backend for its Docker
persona (ADR 0011); code-pantry is the third (`targets/code-pantry/`,
ADR 0012), with removable media on the vm backend; jat-util is the fourth
(`targets/jat-util/`, ADR 0014), judged by a probe of the machine it set up.

`CLAUDE.md` is a symlink to this file.

## Status

Built, with four targets and four backends (local, container, vm, and
sprite, which is written and has not been exercised). What each run found,
and the comparison between runs, is not here: run records and findings are
kept in the maintainer's notes (ADR 0013).

Staging toy-gateway needs the supaverse checkout at the company's pinned
commit (`ebbe298`). The checkout's main has moved to a regenerated 0.2.0
bundle, so stage from a detached worktree or re-pin the company. Run ids are
dates plus a counter and are never reused; two runs share the suffix `-02`,
so read them by date.

**Second target: surfactor (2026-11-29, ADRs 0008 and 0009).** A company can
be a folder of documents with no bundle (`companies/fernmarsh-vets`, a clinic
whose network is surfactor's reporters lab). A target can be staged from a
release (`--commit` must be a tag; assets are downloaded once, checked
against GitHub's digest and copied to `downloads/`). The `container` backend
runs the adopter on the target's Docker network behind a gate it can't
undo. Stages can come from the product running on the adopter's own
database after the run, gated in the same image. surfactor's scorer
(`targets/surfactor/score.py`) runs the adopter's crontab through 15 lab
states and scores the verdicts. Its rule is provisional (ADR 0009, H3).
The container run needs a token: `claude setup-token`, saved to
`~/.config/pressure-treatment/claude-token` at mode 600. The Docker persona
waits for a VM backend (H2).

**surfactor's light route (2026-11-30, ADR 0010; first run 2026-12-23, on
the vm backend).** No lab and no container: the adopter builds the clinic's
board from the documents (now with an asset register), and `pt record`
starts the release binary on a
sanitised copy of it (the instance block's `sanitize` blanks every outward
URL), and the instance check replays the estate's outages through it
(`targets/surfactor-board/replay.py`, estate pinned from supaverse
`supaverse estate`) and writes `score/instance/board-score.json`, which the
scorer lifts into the record. Findings: `missing_dns_in_path`, `false_red`,
`missed_red`, `unmapped_node`, `unmatched_path`.

**The vm backend (2026-12-09, ADR 0011).** A throwaway Debian VM per run (Vagrant + libvirt, the target's
`vm/Vagrantfile`), with a NIC on the lab's Docker bridge at 172.28.0.60 and
a libvirt network filter on every NIC as the gate, so an adopter that is
root on its box with Docker still cannot reach this host. `pt run
--preflight` does everything but the adopter (no token needed). A database
the adopter keeps outside `/work` (a Docker volume) is copied, WAL
included, to `<run>/vm/found/`, and the instance check reads it when the
workspace has none (ADR 0011 amendment 1). Runs can go side by side:
three boxes at once (`PT_VM_MAX`), the rest wait (amendment 3).

**Third target: code-pantry (2026-12-19, ADR 0012).**
An offline readiness inventory, staged from a checkout at a commit,
run on the vm backend with no lab and three drives on the
VM's USB bus (`vm.media`: formatted as shops sell them, mounted under
`/media/admin/`). No product is started afterwards: the checker
(`targets/code-pantry/stages.py`) reads the pantry the runner collected
from the PC and what it copied off each drive (`<run>/vm/media/<id>/`).
Company `tallowbrook-surveys` (or `tallowbrook-always-on`, whose ARCHIVE drive must stay
plugged in), persona `office-it-3h`. A drive can be pulled
mid-run (`unplug_when`, amendment 2). `targets/code-pantry-place/`
(amendment 3) is the same firm and drives on a PC with Go, for a commit whose
`place` copies; persona `office-it-go-3h`.

**Fourth target: jat-util (2026-12-23, ADR 0014).** A new
laptop with a standard build and a second account, on the vm backend, staged
from a release tag. The adopter downloads the release as the README says.
`vm.probe` runs on the box after the adopter and writes `<run>/vm/probe.json`;
`targets/jat-util/stages.py` judges it. Company `larkmoor-exhibits` (its
bundle from the old laptop is made by `old-laptop/make-bundle.sh`), persona
`laptop-owner-3h`. A second scenario, `targets/jat-util-release/` (ADR 0015),
has the adopter cut a release with `jat release`, against a bare repository,
a hook and a stand-in `gh` on the VM. Company `larkmoor-touchwall`, persona
`release-dev-2h`; staged with `TARGET=jat-util-release REPO=../jat-util`.

**The depth mode (2026-12-24, ADR 0016).** Beside "can a stranger set it up":
a machine that already has a past, a longer stay, products used together and
through their screens, and afterwards an informed assessment against the
target's own registers, by the operator's session and never by the adopter.
First target `targets/ubervent-itapp/`: companies `pellbrook-house` (starts
from Ubervent, persona `home-keeper-weekend`) and `thornquay-instruments`
(starts from ITApp, persona `it-admin-week`), and three firms that
keep their own service desk (amendment 1):
`hollinwick-joinery` with Spiceworks (`spiceworks-admin-week`), whose list is
in AssetTiger and which starts with neither program,
`averstoke-lettings` with Freshdesk (`freshdesk-lead-week`) and
`brackenmoor-freight` with Jira (`jira-service-manager-week`).
A second scenario, `targets/ubervent-itapp-wants/` (amendment 2), tries both on
an idea neither claims to serve: a charity shop scanning donated books against
its customers' wants. A stage not reached there is an answer, not a fault.
Company `marrowbank-opshop`, persona `op-shop-coordinator-week`; staged with
`TARGET=ubervent-itapp-wants REPO=../itapp`.
A third, `targets/ubervent-pantry/` (amendment 3), is Ubervent alone with a phone
that has a camera (`vm/prepare/hands`): a household puts its food in by barcode
and lives with it for a fortnight. Company `dunmarrow-house`, persona
`household-shopper-fortnight`; staged with `TARGET=ubervent-pantry
REPO=../ubervent` and no `ALSO`.
A fourth, `targets/ubervent-scanner/` (amendment 4), is the same house months
later, with many things to do at once, a slow signal and none. It shares the
pantry's `vm/`. Company `dunmarrow-january`, persona `household-sorter-weekend`;
staged with `TARGET=ubervent-scanner REPO=../ubervent`.
A fifth, `targets/ubervent-stocktake/` (amendment 5), is the same house at the end
of the year: a count that lunch interrupts, a number to keep, something lost and
asked for, a loan with a day. Company `dunmarrow-stocktake`, the same persona; staged
with `TARGET=ubervent-stocktake REPO=../ubervent`.

**Baseline runs (2027-01-01, ADR 0018).** `targets/bas-by-hand/` is a job done by
hand with no product: `make stage BASELINE=1 TARGET=bas-by-hand BACKEND=vm
COMPANY=<path> PERSONA=<path>`. The client and his answers are kept outside this
repository; `example/` is the invented one the tests use. Don't add a real one,
and don't report a score until its key names who checked it.

**The idea mode (2027-01-01, ADR 0017).** `skills/pressure-treat-idea/` walks an
idea through before it is built. It uses none of the runner: no target, no `pt`.
`walks.py` counts the steps and fills in the page. The page's format is
provisional until James has reviewed it.

## Read in this order

1. `DESIGN.md` — the loop, personas, companies, the run record, the issue
   policy, triage, the rubric, what is still open.
2. `docs/adr/` — the kickoff's decisions; relitigate there, not in code.
3. `docs/research.md` — what setup benchmarks, simulated-user studies and
   the agent-documentation study say, and what this repo did about each.
4. `templates/` — the adopter prompt, the fieldtest issue template
   (canonical; installed in blast-radius as
   `.github/ISSUE_TEMPLATE/fieldtest.md`) and the run-record schema.
5. Past runs — a record and its `adopter/`, in the maintainer's notes
   (item 7), before changing anything.
6. Siblings: [blast-radius](https://github.com/gostega/blast-radius) is the
   product under test (`docs/TRIAGE.md` there is the other half of the
   loop); [supaverse](https://github.com/gostega/supaverse) supplies
   companies (worlds and, when it exists, `artifacts/`).
7. Working-out that is not needed to write the next commit (run records,
   briefs, session reports, probe notes, the gotcha register) is in James's vault under
   `APPDEV/PressureTreatment/`, not here.

## Rules that should not drift

- **The adopter never reads the target's source** (blast-radius: `core/`).
  It runs it. The transcript audit counts reads of the target's `source`;
  one is an invalidation.
- **The adopter never sees the answer key**: no `registers/`, no `truth/`,
  no `incidents/`, no `world.yaml`, no degradations list, no rubric.
  Enforced by what `pt stage` copies, which refuses answer-key-shaped
  paths; a target redacts its own copies of the answer key
  (blast-radius: its vendored bundle).
- **Every run leaves a run record**, written by `pt record`, not the
  adopter. It is written to `runs/<id>/`, which is gitignored, and saved to
  the maintainer's notes; none is committed here (ADR 0013). Stages are verified from artefacts; the adopter's claim is
  kept beside them.
- **The adopter drafts issues; the runner files them**, after the audit and
  the leak check, under the policy: one per distinct failure, search first,
  bug or feature never both, full citation, no answer-key content,
  `fieldtest` label.
- **Triage belongs to the target.** This repo files and scores; it does
  not fix the product.
- **Product knowledge lives in `targets/`, not in Go.** A new target is a
  new `target.yaml`; a new evidence kind is a reviewed change to `target/`
  and `verify/` with an ADR 0007 amendment.
- **Change one variable at a time** between runs: persona, company,
  target, or target commit. A run directory is never reused.
- **Nothing real.** No real company names, endpoints or identifiers in a
  persona, a company or an issue.

## Layout

```
cmd/pt/        the runner: stage | run | check | score | record
persona/       strict persona loader          company/   strict company loader
target/        strict target loader: the product under test (ADR 0007)
stage/         workspace builder, stopgap artifacts, answer-key refusal
prompt/        adopter prompt from templates/adopter-prompt.md
runner/        backends: local (claude -p), sprite (sprites-go), container (target network + gate), vm (Vagrant + libvirt filter); transcript writer; action budget
instance/      the product started on a (sanitised) copy of the adopter's database after the run (ADR 0007 amendment 1, ADR 0010)
transcript/    stream-json parser; audit (source reads, escapes, shell commands)
leak/          answer-key token check          verify/    stages from artefacts
record/        run record + schema validation  score/     the target's scorer over the adopter's work
targets/ personas/ companies/ templates/ docs/
runs/          gitignored: this machine's runs   testdata/      fixtures
```

## Commands

```bash
make test                                  # gofmt, go vet, go test, the targets' Python tests (stage test needs ../blast-radius and ../supaverse)
make stage COMMIT=<sha> RUN=runs/<id>      # workspace + prompt; TARGET=<id> REPO=<checkout> (default blast-radius, ../blast-radius)
make run RUN=runs/<id> [BACKEND=sprite]    # the adopter; local needs a working `claude`, sprite needs SPRITE_TOKEN and CLAUDE_CODE_OAUTH_TOKEN
# surfactor: bring the lab up first (../surfactor/reporters/lab/lab.sh up && lab.sh seed), then
make stage TARGET=surfactor COMMIT=v0.10.0 PERSONA=personas/sre-buyer-3h.yaml COMPANY=companies/fernmarsh-vets BACKEND=container RUN=runs/<id>
make run RUN=runs/<id> BACKEND=container   # token: CLAUDE_CODE_OAUTH_TOKEN or ~/.config/pressure-treatment/claude-token (0600)
# surfactor, Docker persona: the same lab, the adopter on a throwaway VM (ADR 0011; Vagrant + libvirt, the operator in the libvirt group)
make stage TARGET=surfactor COMMIT=v0.10.0 PERSONA=personas/docker-selfhoster-3h.yaml COMPANY=companies/fernmarsh-vets BACKEND=vm RUN=runs/<id>
make preflight RUN=runs/<id>               # box up, gate proved, workspace in and back, no adopter, no token (~15 min, mostly provisioning)
make run RUN=runs/<id> BACKEND=vm
# surfactor light route: no lab; the replay runs inside `make record`. The board runs in an unprivileged
# network namespace: Ubuntu 23.10+ hosts need sysctl kernel.apparmor_restrict_unprivileged_userns=0 (ADR 0010); Debian is fine
make stage TARGET=surfactor-board REPO=../surfactor COMMIT=v0.15.0 PERSONA=personas/sre-board-2h.yaml COMPANY=companies/fernmarsh-vets BACKEND=vm RUN=runs/<id>
# jat-util: a release tag, and check it is still the latest release, which is what the README downloads
make stage TARGET=jat-util COMMIT=v0.9.1 PERSONA=personas/laptop-owner-3h.yaml COMPANY=companies/larkmoor-exhibits BACKEND=vm RUN=runs/<id>
make run RUN=runs/<id> BACKEND=vm
# ubervent-itapp: two products, each built from the commit given (needs Go and Node 20+ on this host's PATH)
make stage TARGET=ubervent-itapp REPO=../itapp COMMIT=<c> ALSO=ubervent=../ubervent@<c> PERSONA=personas/home-keeper-weekend.yaml COMPANY=companies/pellbrook-house BACKEND=vm RUN=runs/<id>
make check RUN=runs/<id>                   # audit + leak check only
make record RUN=runs/<id>                  # audit, leak check, stages, score, record.json, adopter/
```

## Conventions

- Go, module `github.com/gostega/pressure-treatment`; errors over panics;
  dependencies: `yaml.v3`, `santhosh-tekuri/jsonschema/v6`,
  `superfly/sprites-go`.
- Scoped commit subjects: `personas: …`, `companies: …`, `runner: …`,
  `runs: …`, `templates: …`, `docs: …`, `ci: …`.
- Commits and pushes follow the suite Working Conventions. Stage explicit
  paths. `runs/` is gitignored whole.
- A decision worth relitigating gets an ADR; a paper or product worth
  learning from gets a paragraph in `docs/research.md`.
