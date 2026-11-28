# AGENTS.md — pressure-treatment

pressure-treatment is **a field test for blast-radius**: an agent who works at
a fictional company, with only what an employee would have, sets blast-radius
up from the README and writes up what broke. It tests whether the written
path works for someone who didn't write it.

`CLAUDE.md` is a symlink to this file.

## Status

MVP built and run once (2026-10-09): the `pt` runner (stage, run, check,
score, record), one persona, one company (toy-gateway, stopgap artifacts),
one run on the local backend with its record committed under `runs/`. Its
four issues (blast-radius #4–#7) were triaged and fixed in blast-radius
`438c866`. The review of PR 1 changed the stopgap (reviews are now degraded
and the degradation recorded), made the supaverse pin real, and tightened
the audit, stage-8 verification and the record (ADR 0002 and 0006
amendments). The sprite backend is written and has not been exercised.
Run 02 (2026-11-13) used the same persona and company against blast-radius
`8f4ec06`: stage 8 verified, backtest not passed for the adopter, four issues
(blast-radius #13–#16) filed and fixed in `b418d80`. Staging needs the
supaverse checkout at the company's pinned commit (`ebbe298`); the checkout's
main has moved to a regenerated 0.2.0 bundle, so stage from a detached
worktree or re-pin the company. Run 03 (2026-11-28), same persona and
company against `b418d80`: stage 8 verified, all four run-02 fixes used, the
backtest still not passed, now because the company's only `partial` incident
went to calibration. Two issues (blast-radius #17–#18) filed and fixed in
`cd26da5`. Issues per run have gone 4, 4, 2, and what blocks this persona now
is the company's four reviews rather than the written path. Next: a second
persona, or a company with a second soft-edge incident, rather than run 04 on
the same pair.

## Read in this order

1. `DESIGN.md` — the loop, personas, companies, the run record, the issue
   policy, triage, the rubric, the first findings, what is still open.
2. `docs/adr/` — the kickoff's decisions; relitigate there, not in code.
3. `docs/research.md` — what setup benchmarks, simulated-user studies and
   the agent-documentation study say, and what this repo did about each.
4. `templates/` — the adopter prompt, the fieldtest issue template
   (canonical; installed in blast-radius as
   `.github/ISSUE_TEMPLATE/fieldtest.md`) and the run-record schema.
5. `runs/` — read a record and its `adopter/` before changing anything.
6. Siblings: [blast-radius](https://github.com/gostega/blast-radius) is the
   product under test (`docs/TRIAGE.md` there is the other half of the
   loop); [supaverse](https://github.com/gostega/supaverse) supplies
   companies (worlds and, when it exists, `artifacts/`).

## Rules that should not drift

- **The adopter never reads blast-radius source** (`core/`). It runs it.
  The transcript audit counts reads of `core/*.py`; one is an invalidation.
- **The adopter never sees the answer key**: no `registers/`, no `truth/`,
  no `incidents/`, no `world.yaml`, no degradations list, no rubric.
  Enforced by what `pt stage` copies, which refuses answer-key-shaped
  paths; blast-radius's vendored bundle is redacted for the same reason.
- **Every run leaves a run record** in `runs/`, written by `pt record`, not
  the adopter. Stages are verified from artefacts; the adopter's claim is
  kept beside them.
- **The adopter drafts issues; the runner files them**, after the audit and
  the leak check, under the policy: one per distinct failure, search first,
  bug or feature never both, full citation, no answer-key content,
  `fieldtest` label.
- **Triage belongs to blast-radius.** This repo files and scores; it does
  not fix the product.
- **Change one variable at a time** between runs: persona, company, or
  blast-radius commit. A run directory is never reused.
- **Nothing real.** No real company names, endpoints or identifiers in a
  persona, a company or an issue.

## Layout

```
cmd/pt/        the runner: stage | run | check | score | record
persona/       strict persona loader          company/   strict company loader
stage/         workspace builder, stopgap artifacts, answer-key refusal
prompt/        adopter prompt from templates/adopter-prompt.md
runner/        backends: local (claude -p), sprite (sprites-go); transcript writer; action budget
transcript/    stream-json parser; audit (source reads, escapes, shell commands)
leak/          answer-key token check          verify/    stages from artefacts
record/        run record + schema validation  score/     the product's harness over the adopter's registers
personas/ companies/ templates/ runs/ docs/
```

## Commands

```bash
make test                                  # gofmt, go vet, go test (stage test needs ../blast-radius and ../supaverse)
make stage COMMIT=<sha> RUN=runs/<id>      # workspace + prompt
make run RUN=runs/<id> [BACKEND=sprite]    # the adopter; local needs a working `claude`, sprite needs SPRITE_TOKEN and CLAUDE_CODE_OAUTH_TOKEN
make check RUN=runs/<id>                   # audit + leak check only
make record RUN=runs/<id>                  # audit, leak check, stages, score, record.json, adopter/
```

## Conventions

- Go, module `github.com/gostega/pressure-treatment`; errors over panics;
  dependencies: `yaml.v3`, `santhosh-tekuri/jsonschema/v6`,
  `superfly/sprites-go`.
- Scoped commit subjects: `personas: …`, `companies: …`, `runner: …`,
  `runs: …`, `templates: …`, `docs: …`, `ci: …`.
- Commit locally; never push unasked. Stage explicit paths. `runs/*/workspace`,
  transcripts and the sprite's home are gitignored.
- A decision worth relitigating gets an ADR; a paper or product worth
  learning from gets a paragraph in `docs/research.md`.
