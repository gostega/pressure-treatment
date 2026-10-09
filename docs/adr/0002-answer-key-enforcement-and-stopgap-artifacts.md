# ADR 0002 — The answer key is kept out by staging, and the stopgap company carries rounded losses

Status: accepted, 2026-10-09.

## Decisions

1. **`pt stage` builds the adopter's workspace from an explicit allow-list**
   and refuses to finish if any path in it is answer-key-shaped
   (`registers/`, `truth/`, `*.summary.json`, `log.jsonl`,
   `degradations.json`, `world.yaml`). The bundle's `incidents/` (what was
   injected) is never copied; only `observed/incidents/` (what the
   organisation recorded) feeds the artifacts.
2. **blast-radius's own checkout is redacted.** The product vendors the
   toy-gateway bundle under `examples/bundles/`, answer key included. The
   stager removes it and the test that depends on it, records both in the
   manifest and the run record, and the prompt tells the adopter the
   directory is absent. This is the first thing the kickoff found: handing
   over a plain checkout would have leaked the key on run one.
3. **The stopgap company's post-incident reviews carry losses rounded to two
   significant figures**: the total, the count of affected units, and the
   three worst-hit units. Without them stages 6–8 are unreachable by
   construction (the organisation's incident records have no loss figures,
   and the truth is hidden), which would make every run stop at stage 5 and
   say nothing about the backtest path. Two significant figures is what a
   finance reconciliation quoted in a review looks like; it is coarse enough
   that the exact truth cannot be read back, and the harness's tolerance is
   an order of magnitude, so the rounding never decides a pass.
4. **Leak hits are reviewed, not auto-invalidating.** The check extracts
   numbers of four or more digits and UTC timestamps from the answer key,
   subtracts everything visible in the staged inputs and the prompt, and
   scans the adopter's output and transcript. A hit can be legitimate: an
   engine that models a mechanism exactly reproduces the truth from the
   observed registers (the control case scores 1.00x). The operator sets
   `invalidated` by hand, with the reason.

## What the stopgap does not test

Discovery. The adopter starts with registers already in blast-radius's
shape under `platform-data/`. Run records say `"artifacts": "stopgap"` and
their stage 3–7 timings are not comparable with a real-artifacts company.
Retire it when supaverse exports `artifacts/`; the rounded-PIR rule above is
the request to supaverse for what a PIR artifact should carry.

## Known contamination

blast-radius's README at the pinned commit describes the toy world's four
incidents and their mechanisms under *Findings from the toy world*. An
adopter at this company therefore knows what incidents to look for before
reading a review. That is the product's README and is not redacted; the
run record's notes say so, and the second company (non-payments) is the fix.
