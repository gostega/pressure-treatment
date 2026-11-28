---
name: Field test finding
about: A problem met while setting blast-radius up at a company, following the written path
title: "[fieldtest] A boundary incident the docs call a methodology reference still gates the backtest, and there is no way to mark it non-gating"
labels: fieldtest
---

**Kind:** feature request

**Run:** run `2026-11-13-toy-gateway-sre-lead-4h-02`, persona `sre-lead-4h`, company `toy-gateway` seed `20261008` (supaverse `0.1.1`), blast-radius `8f4ec06f4ba505d4005d6f086baf1743b8d4c391`

**Following:** docs/DESIGN.md "Backtest gate": "Prefer incidents wholly inside the modelled scope. An incident that crosses an organisational boundary ... makes a poor primary validation case ... Keep it as a methodology reference." Also README "A failing backtest is the right answer"

**Expected:** A way to record the scheme.network incident (mechanism `boundary`) in incidents.json for reference without it deciding the gate; or guidance on what to do.

**What happened:** inc-0004 (scheme.network degraded, severity 0.25) scored 13.28x with ranking WRONG, so the whole backtest FAILED and prospective mode refused, even though inc-0001..0003 passed or were calibrated (1.00x calibrated, 1.97x, 1.28x). The only non-gating flag in incidents.schema.json is `used_for_calibration`, which would be false labelling here. Dropping the incident from incidents.json to get a pass would be exactly the post-hoc rationalisation the README warns against, and nothing says whether that is acceptable for a boundary incident.

**What I did instead, if anything:** Left it in, left the gate locked, and reported that.

**Why it matters for someone in my role:** My director needs to know whether the lock is about the three in-scope incidents or about one out-of-scope one. Today I cannot tell that from the tool, only from reading DESIGN.md and the output together.
