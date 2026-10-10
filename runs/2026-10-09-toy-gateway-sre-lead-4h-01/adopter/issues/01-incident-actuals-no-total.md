---
title: "[fieldtest] incidents.json cannot take an incident total, only per-unit losses"
labels: fieldtest
---
**Kind:** feature request

**Run:** run `2026-10-09-toy-gateway-sre-lead-4h-01`, persona `sre-lead-4h`, company `toy-gateway` seed `20261008` (supaverse `0.1.1`), blast-radius `50736708620cdfb757ef1232e7e833fff0fbe481`

**Following:** `schema/incidents.schema.json`, step: "`actual.units`: Actual lost volume per exposure unit over the window"; README "backtest_cli".

**Expected:** a way to record what I actually have. Our post-incident reviews give a reconciled total (e.g. "about 23,000,000 ... across roughly 50 merchants") and only the three worst-hit merchants by name.

**What happened:** The schema has only per-unit `actual.units`. I entered the three named merchants. The harness then treats the sum of those three as the actual total: ledger incident shows "predicted 29,457,786 actual 12,200,000 ratio 2.41x" when the PIR total is about 23,000,000 (1.28x). Every ratio is wrong by an unknown amount, and each unit with real loss outside the top three shows as "unexpected". Nothing warns that the actuals are partial. I did not invent per-merchant numbers for the other ~47.

**What I did instead, if anything:** Entered top-3 only, noted the PIR total in `source`, and compared by hand to the PIR total.

**Why it matters for someone in my role:** Most organisations have a total plus a few names, not a per-merchant table. The gate that decides whether I can have a number is scored against inputs I cannot supply faithfully, so a pass or fail does not mean what it says.
