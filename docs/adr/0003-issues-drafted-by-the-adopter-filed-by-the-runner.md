# ADR 0003 — The adopter drafts issues as files; the runner files them after the checks

Status: accepted, 2026-10-09. Changes the handoff's loop, which had the
adopter file directly.

## Decision

The adopter writes one file per distinct problem under `out/issues/`,
using the field-test template, and never reaches GitHub. After the run,
`pt record` audits the transcript and runs the leak check; only then does
the operator (or, later, the runner) search open `fieldtest` issues and file
the drafts, recording the numbers in `issues_filed`.

## Why

- The leak check must run before anything leaves the run. An issue that
  quotes a truth value is public the moment it is filed; the design's worst
  hazard would be committed by the design's own loop.
- The adopter needs no network and no credentials. On a sprite the egress
  policy is then just the model and pip, which is the whole point of the
  sandbox (ADR 0006).
- Dedupe is a runner concern. Fifty adopters searching GitHub themselves
  produce fifty judgements of "the same failure"; one filer with the run
  records produces one.

## What does not change

The adopter still writes the issue, in the adopter's words, as a colleague
reporting a problem. The runner files it verbatim with the citation line the
template requires; it does not rewrite it into what the adopter "meant"
(blast-radius's `docs/TRIAGE.md` makes the same promise from its side).
