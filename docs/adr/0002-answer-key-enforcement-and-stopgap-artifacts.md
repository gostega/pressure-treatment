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

## Amendment after the review of PR 1 (2026-10-09)

The first stopgap reviews printed the impairment table from
`observed/incidents/` to the percent. That table is the world's true
propagation, so the reviews gave back exactly what the bundle's
`impact_unknown` and `drop_edges` degradations had taken out of the
registers, and run 01's adopter rebuilt those factors and edges from them.
Run 01's score is therefore the answer-key score with the window shift, not
a score over degraded data; its record's notes say so and its
`artifact_degradations` is empty.

The reviews are now degraded the way the registers are, and the manifest and
run record carry what was done (`artifact_degradations`), as supaverse's
`degradations.json` does for `observed/`:

- `round_losses` — two significant figures for the total, the affected count
  and the three worst-hit units (as before).
- `round_impairment` — the share of requests failing per impaired service is
  given in words to the nearest quarter ("about three quarters"), never to
  the percent.
- `drop_impaired_rows` — one in three of the impaired services beside the one
  that broke go unmentioned, chosen by the world's seed, so the same company
  stages the same way every time; the dropped rows are listed.

A real review does carry error rates, so some of what the first version
leaked was realism; the point of degrading is that a run's score now
measures the written path over data an organisation would actually have,
and that the degradation is recorded rather than implicit.

Two more decisions from the same review:

- **The supaverse pin is checked.** `pt stage` reads `supaverse_version` and
  `seed` from the bundle's `world.yaml`, resolves the company's
  `supaverse_commit` in the checkout to a full sha (recorded in the
  manifest and the record, as blast-radius's already was) and refuses when
  the bundle on disk differs from that commit's. "Change one variable at a
  time" rests on this.
- **The refusal list names `incidents.json`, `/incidents/` and
  `backtest_tolerance.json`.** supaverse 0.2.0 writes
  `observed/incidents.json` with the full per-party truth as `actual`, and
  the world's own tolerance, beside the registers; neither is the
  organisation's data. `out/` is empty at stage time, so the adopter's own
  files of those names, written later, are unaffected.
