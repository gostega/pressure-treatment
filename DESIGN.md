# pressure-treatment — design notes

Status: proposal, nothing built. Handoff for the kickoff session, written
2026-10-09 from the discussion in the blast-radius session. Challenge each
decision before building on it.

## What this is

A field test for [blast-radius](https://github.com/gostega/blast-radius): an
agent who "works" at a company, has only what an employee would have, and must
get blast-radius from `git clone` to a passing backtest using nothing but the
product's README and docs — then files what broke.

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

## Vocabulary

| Term | Meaning |
| --- | --- |
| **adopter** | The agent under a persona, doing the setup. Never the author of the product |
| **persona** | Who the adopter is at the company: role, access, time budget, tooling, temperament |
| **company** | A supaverse world (or a party in one) plus the **artifacts** an employee would have |
| **artifacts** | The organisation's own documents: wiki pages, PIRs, config exports, chat threads, the severity framework. Degraded like the world's `observed/` registers, by the same seed |
| **run** | One adopter at one company against one blast-radius commit, start to finish |
| **run record** | The structured result of a run: how far they got, how long each stage took, what they scored, what they filed |
| **triage** | A blast-radius session reading the filed issues, reproducing, fixing or closing with a reason |

## The loop

```
persona x company x blast-radius@commit
        │
        ▼
   adopter run (a cloud session; README only; no product source; no answer key)
        │
        ├── run record  → this repo (runs/)
        └── issues      → gostega/blast-radius, label `fieldtest`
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

**Sees:** the company's artifacts; blast-radius's README, `docs/`, `schema/`
and `examples/`; the CLIs; their persona's tooling.

**Does not see:** blast-radius's `core/` source (they may run it, not read it);
the world's `registers/` (the answer key); `truth/`; the degradations list;
this repo's rubric. The runner enforces this by what it checks out and mounts,
not by asking nicely.

An adopter that reads the source is not testing the README. An adopter that
reads the answer key is not doing discovery. Both are run invalidations and
the run record says so.

## Personas

Parameterised, not prose. Vary the constraints more than the company:

| Field | Examples |
| --- | --- |
| role | SRE lead, platform engineer, finance analyst, incident manager |
| access | wiki read; config export; incident channel; warehouse query; none of the above |
| tooling | full shell; Python but no Docker; spreadsheet only |
| time budget | 1 hour, 4 hours, a working day |
| temperament | reads everything first; tries the first command; skips to the examples |
| goal | "give me a number for Friday's change"; "find what we're under-ranking"; "is this tool worth a week?" |

The awkward personas are the valuable ones. A finance analyst with no shell
finds a different class of problem than an SRE with everything.

## Companies

A company is a supaverse world plus artifacts. The first two:

- **toy-gateway** (payments) — exists in supaverse today; artifacts do not.
- **a non-payments world** — requested of supaverse: multi-tenant SaaS,
  tenants as the exposure unit, `request_count` as the metric, an identity
  provider at the boundary, daily volume buckets. Everything the toy gateway
  does not exercise.

Until supaverse exports `artifacts/`, a stopgap company is the world's
`observed/` registers handed over as "the data the platform team already
has". That is a weak test (the adopter skips discovery) and the run record
must say `artifacts: stopgap`.

## The run record

One JSON file per run in `runs/`, written by the runner from the adopter's
transcript and outputs, never by the adopter:

```json
{
  "run_id": "2026-10-09-saas-sre-lead-01",
  "persona": "sre-lead-4h",
  "company": {"world": "toy-gateway", "seed": 20261008, "supaverse": "0.1.1", "artifacts": "stopgap"},
  "blast_radius": "56d9e71",
  "stages": {
    "clone_and_run_example": {"reached": true, "minutes": 6},
    "vocabulary_declared":   {"reached": true, "minutes": 14},
    "severity_imported":     {"reached": true, "minutes": 22},
    "services_and_edges":    {"reached": true, "minutes": 61},
    "usage_mapped":          {"reached": false},
    "volume_wired":          {"reached": false},
    "incidents_found":       {"reached": false},
    "tolerance_declared":    {"reached": false},
    "backtest_run":          {"reached": false}
  },
  "score": null,
  "derived_vs_stated_findings": 3,
  "issues_filed": ["gostega/blast-radius#12", "gostega/blast-radius#13"],
  "invalidated": null
}
```

The stages are blast-radius's own bootstrap stages 0–8. `score` is the
harness's result against the bundle's truth when the adopter reached a
backtest; the runner computes it, the adopter never sees the truth.

## Issue policy

Issues go to `gostega/blast-radius` with the `fieldtest` label and the
template in `.github/ISSUE_TEMPLATE/fieldtest.md` there (canonical copy in
this repo, `templates/`). The rules:

- **One issue per distinct failure per run.** Not one per stumble.
- **Search before filing.** If an open `fieldtest` issue describes the same
  failure, comment on it with the run id instead of opening another.
- **Bug or feature request, labelled as such, never both in one issue.**
- **Every issue cites**: persona, company (world, seed, supaverse version),
  blast-radius commit, the README or doc step being followed, what was
  expected, what happened, and the exact command or file. No answer-key
  content, ever — the adopter does not have it, and an issue that quotes it
  is an invalidated run.
- **Tone**: a colleague reporting a problem, not a reviewer grading a PR.

## Triage

A blast-radius session owns this. For each open `fieldtest` issue: reproduce
from the citation; fix in a PR, or close with a reason (`not_planned` with a
sentence, or `duplicate`). A fix that changes the README should name the
issue. Unreproducible issues go back with a question, not a close.

Keep a count: issues filed, fixed, closed-not-planned, per blast-radius
commit. When fixed-per-run trends to zero on a persona, retire that persona
or make it harder.

## Rubric (for the runner, not the adopter)

Scored from the run record, per run:

1. Furthest stage reached, and minutes to each.
2. Backtest score against truth, when reached (the harness's own ratio and
   ranking, plus whether the adopter's declared tolerance was honest).
3. Derived-vs-stated findings surfaced, against the world's known under-ranked
   services.
4. Issues filed: count, and after triage, how many were real.
5. Invalidations.

Compare across blast-radius commits for the same persona and company. That
curve is the product's usability over time.

## Runner

Start manual: one cloud session, one persona, one company, the operator
reads the transcript and writes the run record. Automate only once the issue
template and rubric have stopped changing. The automated shape is one session
per (persona, company) via `create_session` with the right repos attached and
a pinned blast-radius commit, a prompt built from the persona file, and a
post-run step that writes the record and scores it.

## Side effect: where the bootstrap skills get written

blast-radius's design holds its bootstrap skills (stages 0–8) until "there is
a real environment to write them against". A supaverse company with
artifacts is that environment. Adopter runs produce exactly the prompts and
templates those skills need; they are drafted here from what adopters did and
graduate into blast-radius `skills/` once they have carried a few adopters
through.

## Hazards

- **Shared blind spots.** Agent adopters testing an agent-written product
  find mechanical breaks reliably and miss "this would never fly at my
  company" reliably. Keep an occasional human adopter pass.
- **Answer-key leakage.** The single most damaging mistake. Enforce by
  checkout, not by instruction; grep run transcripts for register ids and
  truth values; invalidate on a hit.
- **Issue noise.** Without dedupe and triage, fifty runs make fifty copies of
  the same complaint. The policy above exists for this.
- **Cost.** A run is a long agent session. Run few, read them properly, and
  change one variable at a time.
- **Nothing real.** Same rule as supaverse: no real company names, endpoints
  or identifiers in a persona, a company or an issue.

## Repository shape (proposed)

```
personas/      one YAML per persona
companies/     one directory per company: which world, seed, supaverse version, where artifacts come from
templates/     the fieldtest issue template (canonical), the run-record schema, the adopter prompt skeleton
runner/        manual at first (a checklist); later the session fan-out
runs/          run records, one JSON per run
docs/          this design, ADRs, the rubric
```

## MVP

1. One persona (SRE lead, 4 hours, full shell, wiki + config access), one
   company (toy-gateway, stopgap artifacts), one manual run against
   blast-radius `56d9e71`. Write the run record by hand.
2. File its issues under the policy; have a blast-radius session triage them.
3. Second run against the fixed commit. Compare.
4. Only then: a second persona, then the SaaS company when supaverse has it.

## Open questions for the kickoff

- Runner language and shape: a Makefile and a checklist, or Go like the
  siblings?
- Should the adopter be allowed to ask a "colleague" (a second agent with
  the artifacts but also no answer key) questions, as a real employee could?
- Run records: commit them here, or keep them in the vault and commit only
  summaries?
- How is a persona's time budget enforced in a cloud session — wall clock,
  turn count, or token budget?
