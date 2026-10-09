---
title: "[fieldtest] exposure_cli errors on several volume metrics; README commands never show --metric"
labels: fieldtest
---
**Kind:** bug

**Run:** run `2026-10-09-toy-gateway-sre-lead-4h-01`, persona `sre-lead-4h`, company `toy-gateway` seed `20261008` (supaverse `0.1.1`), blast-radius `50736708620cdfb757ef1232e7e833fff0fbe481`

**Following:** README "Try it", step: `python3 -m core.exposure_cli examples/acme-payments --service auth-token --prospective`

**Expected:** the same shape of command to work on my registers, or the README to say a metric must be named when volume has more than one.

**What happened:** `python3 -m core.exposure_cli out/registers --service ledger --from 2026-09-07T12:00:00Z --to 2026-09-07T13:00:00Z` printed `error: exposure_unit_volume carries several metrics ['attempted_value_minor_units', 'request_count']; choose one`. Only `--help` shows `--metric`; the README never mentions it. The platform export legitimately has two metrics, so this is the normal case for a real company. It also means the figure's unit has to be chosen by me with no guidance on which to prefer.

**What I did instead, if anything:** Used the incidents' metric (backtest ran without it). Did not get to a per-hour figure anyway because of the gate.

**Why it matters for someone in my role:** My first real command fails on the README path, and the choice of denominator changes the number I give my director.
