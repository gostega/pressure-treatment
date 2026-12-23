# ADR 0007 — The product under test is a target, declared in a file

Status: accepted, 2026-11-28. Built; verified against the committed runs
(below). No run has used a second target yet.

## Context

pressure-treatment was built to field-test blast-radius, and the runner
knew it. The Go code hard-coded the checkout's name (`blast-radius`), the
source the adopter may not read (`core/*.py`), the two redacted paths, the
nine bootstrap stages and how each is verified, the backtest fingerprint's
file list, the tolerance-before-backtest check, the scorer (`score.py`,
embedded in the binary), and the issue tracker. The prompt template named
the product, `core/`, `examples/bundles/` and `docs/DESIGN.md` in its text.

The loop itself never depended on blast-radius. A persona at a company, a
README and nothing else, stages verified from artefacts, a score where
there is ground truth, issues drafted by the adopter and filed by the
runner: all of that applies to any product with a README. blast-radius was
the first target, not the only one (James, 2026-11-28).

## Decision

**A target is `targets/<id>/target.yaml`, strictly loaded, beside whatever
the target needs (blast-radius: `score.py`).** It declares:

| Field | What it replaces | blast-radius |
| --- | --- | --- |
| `name`, `checkout` | `workspace/blast-radius`, the prompt's product name | `blast-radius` |
| `source: {dir, ext}` | `core/*.py` in the audit and the prompt | `core`, `.py` |
| `redact`, `redaction_note` | `stage.Redactions`, the prompt's sentence about them | `examples/bundles`, `tests/test_bundle.py` |
| `stage_table` | "the bootstrap table in docs/DESIGN.md" | same |
| `registers_marker` | `services.json` as the marker of the adopter's directory | same |
| `stages` | `verify.Names` and the code that checked each | the nine stages |
| `preregistration` | the tolerance-written-before-backtest check | `backtest_tolerance.json`, the harness's CLIs |
| `scorer` | the embedded `score.py` call | `python3 -I {target}/score.py …` |
| `issues` | `gostega/blast-radius`, `fieldtest` | same |

Stage evidence comes in four kinds, exactly one per stage:

- `command`: a shell command, not failed, containing every given string;
- `files`: named files under the register directory, each non-empty JSON;
- `implied_by`: reached when any named stage is (blast-radius's stage 1,
  which has no artefact of its own);
- `result`: a JSON file the product wrote, with an optional `passed` field
  and an optional fingerprint over named files. This is blast-radius's
  stage 8, generalised.

These four are what blast-radius needed. A target that needs a fifth kind
adds it to `target/` and `verify/`, with a test, and this ADR gets an
amendment. Inventing kinds no target needs yet would be guessing.

**A scorer is a command** with placeholders `{target}`, `{checkout}`,
`{bundle}`, `{registers}` and `{out}`. It prints
`{"adopter": {...}, "world": {...} | null}` or `{"error": "..."}`. Each
score object must carry a boolean `passed`; the rest is the target's own
shape and is recorded verbatim. A target with no scorer is scored on stages
alone and its record's `score` is null.

**A company may pin a target** (`target:` in `company.yaml`), and the stager
refuses any other. toy-gateway does: its stopgap hands over blast-radius's
register files and would make no sense for another product.

**The CLI** is `pt stage --target <id> --repo <checkout>`.
`--blast-radius <checkout>` stays as shorthand for
`--target blast-radius --repo <checkout>`. On `score` and `record` the
harness override is `--harness`, with `--blast-radius` kept as an alias.
The Makefile takes `TARGET` (default `blast-radius`) and `REPO` (default
`../$(TARGET)`).

## What changed in the records, and what did not

- `stage.json` gains `target`, `target_commit` and `target_repo`.
  `blast_radius` is no longer written. Manifests from before this ADR load
  as target `blast-radius`.
- `record.json` gains `target: {id, commit}`. `blast_radius` is no longer
  written. The schema accepts either, so every committed record still
  validates, and a test keeps checking that.
- The schema no longer lists blast-radius's stage names and no longer caps
  `furthest_stage` at 8. `score` and `score_world` now only require
  `passed`. The blast-radius shape is documented as the target's own, not
  enforced. A target may later ship a schema for its score; none does yet.
- The JSON names `tolerance_written_at`, `first_backtest_at` and
  `tolerance_rewritten_after_backtest` keep their blast-radius names so the
  schema and the rubric do not churn. For any target they mean "the
  preregistration file" and "the target's check".
- Scores are now recorded exactly as the scorer printed them. One visible
  difference for blast-radius: an empty `"skipped": []` is kept, where the
  old Go type dropped it.

## Verified

- The prompt rendered from the target file for run 2026-11-13's manifest is
  byte-identical to that run's committed `prompt.md` (`prompt` test). So run
  03 changes only the blast-radius commit, as "change one variable at a
  time" requires.
- The old and new runners staged toy-gateway against blast-radius `8f4ec06`
  and supaverse `ebbe298`. All 58 staged files matched by hash, and the two
  prompts matched.
- The old and new runners scored the committed 2026-11-13 registers. Apart
  from the `skipped: []` above, they produced the same scores as each other
  and as the committed `score.json`.
- The tolerance-write regexp and the source-read patterns built from the
  target file are the old ones, character for character (tests).

## What is still blast-radius-shaped

- **Companies.** Every company is a supaverse world with a bundle, and the
  stopgap writes blast-radius's registers. The leak check needs a bundle. A
  product with no ground truth to hide needs a company without a bundle,
  probably just a directory of artefacts and a brief. That's the next
  change once a second target exists to need it.
  *Done 2026-11-29: ADR 0008, the `documents` artifacts kind.*
- **The issue template** (`templates/fieldtest-issue.md`) is the canonical
  copy of blast-radius's `.github/ISSUE_TEMPLATE/fieldtest.md`. It is
  generic in content; a target with its own template would add `template:`
  under `issues`.
  *2026-12-23: it named blast-radius to every target's adopter. It is now
  rendered with the target's name, and the seed and register lines are left
  out for a company with no world. blast-radius's copy is that rendering.*
- **Filing** is still by hand (DESIGN.md, Open questions). `issues.repo` is
  where it goes; nothing reads the field yet besides the operator.

## Amendment 1 — a fifth evidence kind, `instance` (2026-11-29)

surfactor keeps what an adopter builds (paths, nodes, deadlines, the event
log) in its database and serves it from its API. None of the four kinds
can read it. A stage may now declare `instance: true`, with a target-level
`instance:` block:

| Field | Meaning | surfactor |
| --- | --- | --- |
| `binary` | the executable, relative to the checkout | the staged release binary |
| `database` | the file name the adopter's own instance wrote | `surfactor.db` |
| `env` | the instance's environment; `{database}`, `{port}` | `ENV_DB_PATH`, `SURFACTOR_PORT` |
| `ready` | a GET path that answers 200 once up | `/api/version` |
| `check` | the target's checker; `{target}`, `{url}` | `python3 -I {target}/stages.py {url}` |

At record time (`instance/`), the runner works in this order:

1. Find the most recently modified `database` anywhere in the workspace.
2. Copy it, with its `-wal` and `-shm`, into a scratch directory. The
   adopter's file is never opened for writing.
3. Start `binary` in its own process group on a free loopback port, with
   only `PATH`, `HOME` and `env`.
4. Wait for `ready`, then run `check`.
5. Stop the process group: SIGTERM, then SIGKILL after five seconds.

The checker prints
`{"stages": {"<name>": {"reached", "evidence", "at"}}}` or `{"error"}`.
An error, a missing database or a binary that never answers leaves every
instance stage unreached, with the reason as its evidence. A stage the
checker leaves out is unreached.

Why the public API and not the database: it's what the adopter used, it
keeps SQLite out of the Go code, and what each stage means stays in the
target's checker, not in Go. The checker has no timestamp to give unless
the API carries one, so `minutes` is set only when the checker reports
`at`.

Not covered: anything the product keeps only in its process environment.
surfactor's write token is the case. A restarted instance can't show
whether the adopter set one, so that stage uses `command` evidence from
the transcript instead.

Tests: `instance/` starts a stand-in product built from
`instance/testdata/fakeapp`. Its checker must see the `-wal`, the
adopter's file must be unchanged, and the process must be gone afterwards.
An instance that never answers is stopped and reported. `verify/` applies a
report, and `target/` refuses an instance stage that has no block.

## Amendment 2 — the source can be the whole checkout (2026-12-09, issue #11)

`source: {dir: pkg, ext: .go}` left most of surfactor's Go uncounted. The
root's `main.go`, `mcp.go` and `static.go`, and the Go under `ent/`,
`frontend/`, `reporters/` and `test/`, could be read without the audit
counting it. The review suggested several `source` entries. That would
still need an entry for files at the root, and a root entry is what
surfactor needs anyway: its Go is everywhere, and the files an adopter is
meant to read (README, docs, reporter scripts) are not Go.

So `source.dir` may be `.`, the whole checkout. Then `ext` is required,
and the audit counts any file with that extension at any depth. A Read or
shell read is counted the same way as before. A Grep rooted in the
checkout counts only when its result names a source file, because the
checkout as a whole is not all source. The prompt names the extension
("do not read its `*.go` files, wherever they are") instead of a
directory. Both surfactor targets use it. blast-radius's `core/` source,
its patterns and its prompt are unchanged; tests hold both to the byte.

Same issue: both surfactor targets now redact `backlog/` as well. It is
the developers' task tracker, and its lab tasks describe how the heavy
route's estate is built and broken. `CHANGELOG.md` stays: it says once
that the lab exists, which the redaction note says too.

## Alternatives considered

- **Go plugins or an interface per target.** That puts product knowledge
  back in Go, and adding a target means writing and reviewing code. A data
  file the stager reads is closer to "a persona is parameterised, not
  prose" (DESIGN.md).
- **Keep blast-radius built in and add targets beside it.** That leaves two
  paths, one of them special. Moving blast-radius into the same file format
  as everything else is how the format got tested.
