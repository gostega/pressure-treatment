---
name: Field test finding
labels: fieldtest
title: "[fieldtest] Backtest ranking check fails on a near-tie when the PIR names only the top 3, and the rule is described three ways"
---

**Kind:** bug

**Run:** run `2026-10-10-toy-gateway-sre-lead-4h-02`, persona `sre-lead-4h`, company `toy-gateway` seed `20261008` (supaverse `0.1.1`), blast-radius `438c866d4d7fd3443f33f97f636614f078757feb`

**Following:** README "Things the example does not make obvious", "Partial actuals are normal": "set `units_complete: false`. The backtest then ... checks the named units are among the predicted worst-hit, instead of treating every unnamed unit as a false positive." Also `schema/backtest_tolerance.schema.json` `ranking_top_n`: "The set of the top N units by predicted exposure must equal the top N by actual loss."

**Expected:** with `units_complete: false`, the three PIR-named merchants only have to appear among the predicted worst-hit (README wording).

**What happened:** `python3 -m core.backtest_cli out/registers`, inc-0003 (ledger, ratio 1.28x, total in tolerance) is marked `ranking WRONG` and FAIL:
`top-3 by predicted ['m-0005','m-0016','m-0010'] != by actual ['m-0005','m-0016','m-0026'] (actuals partial: named units must be among the predicted worst-hit)`.
The message states the README rule, but the check applied is top-3 set equality. Predicted exposure for the 3rd and 4th merchants differs by about 1% (6.93M vs 6.86M over the hour, via `exposure_cli`), so a rounded PIR figure decides the pass. Three descriptions (README, schema, output line) say two different things.

**What I did instead, if anything:** nothing; I did not change the tolerance or data after seeing this. The backtest stays failed for other reasons too (inc-0001, inc-0004), so it did not change my conclusion, but I cannot tell whether inc-0003 is a real miss.

**Why it matters for someone in my role:** a PIR usually names the worst three. If the rule is strict set equality, ties at rank N will fail the gate arbitrarily and keep prospective mode locked; if it is the README rule, the check has a bug.
