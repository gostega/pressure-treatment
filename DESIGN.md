# pressure-treatment — design notes

Status: MVP built and run once (2026-10-09). The handoff's proposal was
challenged at the kickoff; what changed is in `docs/adr/` and in *First
findings* below. Challenge each decision before building on it.

## What this is

A field test for [blast-radius](https://github.com/gostega/blast-radius): an
agent who "works" at a company, has only what an employee would have, and must
get blast-radius from `git clone` to a passing backtest using nothing but the
product's README and docs — then writes up what broke.

It tests the one thing the product's own authors cannot: whether the written
path works for someone who didn't write it.

## Why its own repo

- [supaverse](https://github.com/gostega/supaverse) *generates worlds*. This
  repo holds personas, a runner, a rubric and an issue-filing policy. None of
  that is world generation, and supaverse's rule that "the world is the
  product" should not drift.
- blast-radius is the product under test. It must not ship its testers'
  prompts, and the testers must be forbidden from reading its source, or they
  are testing their ability to read Python rather than the README.
- This repo depends on both at pinned versions. Three repos make each pin
  explicit: product, world, field test.

## Targets

blast-radius is the first **target**, not the only one. Everything the
runner knows about the product under test is in `targets/<id>/target.yaml`:
the checkout's name, the source the adopter may run but not read, what is
redacted and why, the stages with the evidence for each, a preregistration
check, the scorer command, and where issues go (ADR 0007). The rest of this
document describes the loop with blast-radius as the example; read
"blast-radius" as "the target" wherever the loop is concerned.

## Vocabulary

| Term | Meaning |
| --- | --- |
| **adopter** | The agent under a persona, doing the setup. Never the author of the product |
| **persona** | Who the adopter is at the company: role, access, time budget, tooling, temperament |
| **company** | A supaverse world plus the **artifacts** an employee would have |
| **artifacts** | The organisation's own documents: wiki pages, PIRs, config exports, the severity framework. Degraded like the world's `observed/` registers, by the same seed |
| **run** | One adopter at one company against one blast-radius commit, start to finish |
| **run record** | The structured result of a run: how far they got, verified from artefacts; what they claimed; what they scored; what they drafted; what the audit found |
| **triage** | A blast-radius session reading the filed issues, reproducing, fixing or closing with a reason |

## The loop

```
persona x company x blast-radius@commit
        │
        ▼  pt stage        workspace: product checkout (answer key redacted), company artifacts, out/
        ▼  pt run          headless Claude Code over the workspace; transcript; action budget
        ▼  pt record       audit + leak check + stages verified + score → runs/<id>/record.json
        │
        ├── run record  → this repo (runs/)
        └── issue drafts → filed on gostega/blast-radius by the runner, label `fieldtest` (ADR 0003)
                               │
                               ▼
                          triage (blast-radius session) → fix, or close with reason
                               │
                               ▼
                     next run against the fixed commit
```

The loop is what makes this an eval instead of a noise generator. A run whose
issues are never triaged has taught nobody anything.

## What the adopter sees, and does not see

**Sees:** the company's artifacts; blast-radius's README, `docs/`, `schema/`,
`examples/` (minus the vendored bundle) and `tests/`; the CLIs; the shell and
file tools; its prompt.

**Does not see:** blast-radius's `core/` source (it may run it, not read it);
the world's `registers/` (the answer key); `truth/`; `incidents/` (what was
injected); the degradations list; `world.yaml` (the spec, which carries the
true loss fractions); this repo's rubric, personas or other runs; the
network, beyond the model and pip.

The stager enforces this by what it copies and refuses to finish if any
answer-key-shaped path is in the workspace (ADR 0002). The sprite backend
enforces the boundary by the machine; the local backend by instruction and
the transcript audit afterwards (ADR 0006). An adopter that reads the source
is not testing the README. An adopter that reads the answer key is not doing
discovery. Both are run invalidations; the record's `audit` shows them and
the operator sets `invalidated`.

## Personas

Parameterised, not prose, in `personas/<id>.yaml`, strictly loaded:

| Field | Examples |
| --- | --- |
| role | SRE lead, platform engineer, finance analyst, incident manager |
| access | wiki export; post-incident reviews; platform data exports; severity framework document; incident channel history; none |
| tooling | full shell; Python but no Docker; spreadsheet only |
| time_budget / action_budget | "4 hours" / 150 tool calls (ADR 0004) |
| temperament | reads everything first; tries the first command; skips to the examples |
| goal | "give me a number for Friday's change"; "find what we're under-ranking"; "is this tool worth a week?" |

Access is a shared vocabulary: a company declares what it `provides`, and
the prompt promises only the intersection, naming what is missing today.
The awkward personas are the valuable ones. A finance analyst with no shell
finds a different class of problem than an SRE with everything.

## Companies

A company is `companies/<id>/company.yaml`: the world, seed, supaverse
version and commit, the bundle path, what it provides, a brief, and where
its artifacts come from. The first two:

- **toy-gateway** (payments) — exists; `artifacts: stopgap`.
- **a non-payments world** — requested of supaverse: multi-tenant SaaS,
  tenants as the exposure unit, `request_count` as the metric, an identity
  provider at the boundary, daily volume buckets. Everything the toy gateway
  does not exercise.

The stopgap hands over the world's `observed/` registers as the platform
team's exports and writes a post-incident review per incident from
`observed/incidents/` plus the truth rounded to two significant figures
(ADR 0002). It is a weak test: the adopter skips discovery. Run records say
`"artifacts": "stopgap"`.

## The run record

One `record.json` per run under `runs/<run-id>/`, validated against
`templates/run-record.schema.json`, written by `pt record` from the
transcript and the workspace, never by the adopter. Beside it: the adopter's
`report.md`, `log.md`, issue drafts and register files under `adopter/`.
The workspace and transcript stay local (ADR 0005).

What it carries, and why:

- `stages`: blast-radius's bootstrap stages 0–8, each **verified from an
  artefact** (a register file that validates, a `backtest_result.json` the
  harness wrote, a command over the example that did not fail) with
  minutes-to-stage from the transcript's timestamps. `claimed_stage` is the
  report's own last line, kept so the gap is visible (docs/research.md).
- `score`: the harness's verdict over the adopter's registers against the
  bundle's truth, computed by the runner with the product's own harness at
  the commit under test, under the adopter's own tolerance. The adopter's
  declared windows, severities and mechanisms are kept; the actuals are the
  truth it never saw. `score_world` is the same registers under the world's
  own tolerance when the bundle carries one (supaverse 0.2.0+): the fixed
  bar that is comparable across runs, where `score.passed` is partly a
  property of what the adopter chose to declare.
- `tolerance_written_at`, `first_backtest_at`,
  `tolerance_rewritten_after_backtest`: the tolerance's order of
  declaration from the transcript, because the file's own `declared_at` is
  the adopter's claim (run 01's adopter dated its tolerance three hours
  before its session began).
- `audit`: tool calls, shell commands, failures, reads of `core/`, escapes
  from the workspace. A heuristic on the local backend; ADR 0006 lists what
  it misses.
- `artifact_degradations`: what the stager coarsened in the company's
  artifacts, so a score can be read against it (ADR 0002).
- `leak`: answer-key tokens looked for, how many were excluded as visible,
  hits with context. Reviewed, not auto-invalidating.
- `issues_drafted` / `issues_filed`, `invalidated`, `notes`.

## Issue policy

The adopter drafts; the runner files (ADR 0003). Issues go to
`gostega/blast-radius` with the `fieldtest` label and the template in
`.github/ISSUE_TEMPLATE/fieldtest.md` there (canonical copy in this repo,
`templates/`). The rules:

- **One issue per distinct failure per run.** Not one per stumble.
- **Search before filing.** If an open `fieldtest` issue describes the same
  failure, comment on it with the run id instead of opening another.
- **Bug or feature request, labelled as such, never both in one issue.**
- **Every issue cites**: persona, company (world, seed, supaverse version),
  blast-radius commit, the README or doc step being followed, what was
  expected, what happened, and the exact command or file. No answer-key
  content, ever — the leak check runs before anything is filed.
- **Tone**: a colleague reporting a problem, not a reviewer grading a PR.
  The runner files the draft verbatim.

## Triage

A blast-radius session owns this (`docs/TRIAGE.md` there). Keep a count:
issues filed, fixed, closed-not-planned, per blast-radius commit. When
fixed-per-run trends to zero on a persona, retire that persona or make it
harder.

## Rubric (for the runner, not the adopter)

Scored from the run record, per run:

1. Furthest stage reached (verified), and minutes to each; the gap to the
   claimed stage.
2. Backtest score against truth, when reached (the harness's own ratio and
   ranking, under the adopter's tolerance and the world's), plus whether the
   adopter's declared tolerance was honest: `tolerance_rewritten_after_backtest`
   is false.
3. Derived-vs-stated findings surfaced, against the world's known
   under-ranked services (operator-counted for now).
4. Issues drafted: count, and after triage, how many were real.
5. Invalidations.

Compare across blast-radius commits for the same persona and company. That
curve is the product's usability over time. Compare the same cell repeated:
that spread is the adopter's variance, and a finding that appears in one run
of three is still a finding.

## Runner

`pt` (ADR 0001): `stage`, `run`, `check`, `score`, `record`. Backends:
`local` (verified) and `sprite` (written, unexercised) (ADR 0006). The
Makefile wraps the five for one run. Automate the fan-out (one sprite per
persona × company from a checkpoint) once the template and rubric have
stopped changing; they changed during the first run.

## First findings (run 01, 2026-10-09)

`runs/2026-10-09-toy-gateway-sre-lead-4h-01/`. SRE lead, toy-gateway
stopgap, blast-radius `5073670`, local backend, Sonnet.

- **The written path works to stage 8 for this persona at this company.**
  Install, tests, both example commands, registers from the exports,
  incidents from the reviews, a tolerance declared before the first
  backtest, the backtest run, prospective mode correctly refused. Sixteen
  tool calls, two minutes, $0.36.
- **The score reproduces supaverse's published findings, but not for the
  reason first claimed.** Control case 1.30x with the wrong ranking (the
  review's shifted window), cache 1.64x, auth 3.95x, scheme degradation
  16x. The reviews in run 01 gave the impairment table to the percent, which
  handed back the two factors and two edges the bundle's degradations had
  removed, and the adopter rebuilt them from the reviews. So this is the
  answer-key score with a window shift, not a score over degraded data
  (ADR 0002, amendment). The reviews are degraded from run 02 on. The
  adopter's own backtest failed harder (2.4x, 10x, 2.8x, 49x) because it
  could only enter the three named merchants per incident; that is issue
  #4 and a real finding about `incidents.json`.
- **Four issues**, all citing a step: no way to give an incident total;
  `--metric` undocumented and required with two metrics; no "now do it for
  your company" path and no validator CLI, with a silent `impact_factor`
  default on an edge whose notes say 65%; the retry gap explained in the
  README but not actionable by an adopter. Filed as gostega/blast-radius#4–#7
  and all four fixed in blast-radius `438c866`, the commit run 02 should
  target.
- **The action budget never bound.** The agent chains reads into one tool
  call (16 calls, 88 shell commands by the audit's count) and finished in two minutes. A
  tool call is not an hour-sixtieth of a persona; see ADR 0004's note.
- **The product's README contaminates stage 6–8 at this company**: it
  describes the toy world's incidents and the retry gap, and the adopter
  cited it. The non-payments company is the fix; until then, read this
  company's stage 6–8 results as "with hints".
- **The stopgap company needs no wiki**: nothing in the adopter's path
  wanted one. It did want the severity framework as a document, and a named
  service for Friday's change; the persona's situation now names neither,
  and the second persona should name a service.

## Run 02 against the fixed commit (2026-10-10)

`runs/2026-10-10-toy-gateway-sre-lead-4h-02/`. Same persona, company,
backend and model; blast-radius `438c866`, the commit that closed #4–#7.
The staged artifacts differ from run 01 only by what the review of PR 1
changed: degraded reviews and the severity-framework pointer.

A later run, `runs/2026-11-13-toy-gateway-sre-lead-4h-02/`, also carries
the `-02` suffix: it was made against `8f4ec06` (after #11 and #12 closed)
in a session that had not seen this record, and its notes say
`5073670 -> 8f4ec06`. Read the three in date order; the next run is 03.

| | run 01 (`5073670`) | run 02 (`438c866`) |
| --- | --- | --- |
| furthest stage (verified) | 8 | 8 |
| tool calls / shell commands | 16 / 88 | 11 / 54 |
| wall minutes / cost | 2 / $0.36 | 1.2 / $0.27 |
| tolerance before first backtest, never rewritten | yes | yes |
| adopter's own backtest | failed | failed |
| score (adopter tolerance): auth, cache, ledger, scheme | 3.95x, 1.64x, 1.30x†, 15.96x | 4.56x, 1.56x, 1.30x†, 13.3x |
| issues drafted / filed | 4 / #4–#7, all fixed | 2 / #11, #12 |

† ranking wrong: the review's shifted window.

- **The fixes landed where the adopter walks.** It ran the new
  `validate_cli` unprompted, used `units_complete: false` and
  `actual.total`, took `--metric` from the README's new section, and set
  `impact_factor` from the reviews with `confidence: asserted` as the README
  now says to. Five fewer tool calls, two fewer issues.
- **What remains is one level down.** #11: with partial actuals the README
  says "named units among the predicted worst-hit", the schema and the check
  say top-N set equality, and a 1% near-tie at rank 3 fails the control
  incident. #12: the README now explains why PIR shares overstate, but still
  gives no step from a share plus a reconciled total to a factor, so the
  backtest fails for every adopter whose first inputs are reviews.
- **Degraded reviews moved the inputs the way they should.** The adopter
  entered 0.75 where run 01 entered 0.65 and 0.8 (the words are coarser
  than the percent), and 0.25 for the degradation's 0.3. `reporting ->
  ledger` was not rebuilt because the review no longer mentioned reporting;
  `router -> scheme.network` was, because `router` survived the drop. The
  ratios moved accordingly and the ranking miss did not: that one is the
  window shift, which no review carries.
- **The budget still never bound**, and the adopter again declined to name
  a service for Friday's change because the persona's situation does not.
  The second persona should name one.

## Hazards

- **Shared blind spots.** Agent adopters testing an agent-written product
  find mechanical breaks reliably and miss "this would never fly at my
  company" reliably. Keep an occasional human adopter pass.
- **Answer-key leakage.** The single most damaging mistake. Enforce by
  staging, audit the transcript, scan for truth values; the operator judges
  a hit (an exact model reproduces the truth; that is a result).
- **Issue noise.** Without dedupe and triage, fifty runs make fifty copies of
  the same complaint. The runner files, so the runner dedupes.
- **Cost.** A run is an agent session; the first was cheap, a four-hour
  persona at a real-artifacts company will not be. Run few, read them
  properly, and change one variable at a time.
- **Nothing real.** Same rule as supaverse: no real company names, endpoints
  or identifiers in a persona, a company or an issue.

## Repository shape

```
cmd/pt/        the runner CLI
persona/ company/ target/ stage/ prompt/ runner/ transcript/ leak/ verify/ record/ score/
targets/       one directory per product under test: target.yaml (+ its scorer)
personas/      one YAML per persona
companies/     one directory per company: company.yaml
templates/     adopter-prompt.md, fieldtest-issue.md (canonical), run-record.schema.json
runs/          one directory per run: stage.json, prompt.md, run.json, record.json, adopter/
docs/          adr/, research.md
```

## Open questions

- Should the adopter be allowed to ask a "colleague" (a second agent with
  the artifacts but also no answer key) questions, as a real employee could?
  Not built; the first run never needed one.
- What does an action budget measure, once agents chain commands? Shell
  commands are recorded now; whether to cap on them, or to drop the time
  budget in favour of a cost cap and a "stop when" rule, is open until a
  persona runs out.
- Filing from the runner: by hand this round (no open `fieldtest` issues to
  dedupe against). Automate once the dedupe rule has been applied by a
  person twice.
