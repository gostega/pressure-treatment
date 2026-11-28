---
name: Field test finding
labels: fieldtest
title: "[fieldtest] No worked path from a PIR's per-attempt failure share to impact_factor / severity; two incidents over-predict 4.5x and 13x"
---

**Kind:** feature request

**Run:** run `2026-10-10-toy-gateway-sre-lead-4h-02`, persona `sre-lead-4h`, company `toy-gateway` seed `20261008` (supaverse `0.1.1`), blast-radius `438c866d4d7fd3443f33f97f636614f078757feb`

**Following:** README "What goes in `impact_factor`": "A PIR's '65% of requests failing' is a per-attempt figure and overstates it when clients retry. If that is all you have, enter it with `confidence: asserted` ... the backtest will show the overstatement, and finance's reconciled figure replaces it later." and "Decide before trusting any ratio under 3x" / the retry paragraph under "Findings from the toy world".

**Expected:** a way to get from what I have (PIRs with "about three quarters failing", "about a quarter", plus a reconciled total per incident) to a usable factor, or a statement of what to do when the backtest overstates.

**What happened:** I entered PIR shares as asserted: api-edge->auth 0.75, api-edge->shared-cache 0.75, scheme.network incident severity 0.25. Backtest (`core.backtest_cli out/registers`): inc-0001 auth 4.54x over (30.4M predicted vs 6.7M), inc-0004 scheme.network 13.28x over (11.0M vs 0.83M), inc-0002 1.55x. The README says retries are the cause and that tuning to pass is forbidden. The README does not say whether the retry-aware factor can be back-solved from the reconciled total, or how to do that without tuning. The only guidance on retries is a supaverse-specific note I cannot act on (the bundle example is not in my checkout). The auth edge also has a note saying 65 percent while the PIR says about three quarters; the README does not say which to prefer.

**What I did instead, if anything:** left the figures as asserted and stopped; reported that the tool cannot give a number yet.

**Why it matters for someone in my role:** every adopter's first inputs are PIR shares. Without a documented step from there to a factor, the backtest fails for everyone and the director gets no per-hour figure.
