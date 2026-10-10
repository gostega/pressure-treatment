---
title: "[fieldtest] README says to decide the retry/impact_factor question before trusting ratios, but gives an adopter no way to"
labels: fieldtest
---
**Kind:** feature request

**Run:** run `2026-10-09-toy-gateway-sre-lead-4h-01`, persona `sre-lead-4h`, company `toy-gateway` seed `20261008` (supaverse `0.1.1`), blast-radius `50736708620cdfb757ef1232e7e833fff0fbe481`

**Following:** README "Findings from the toy world": "Either supaverse exports the effective post-retry fraction as `impact_factor`, or blast-radius gains a retry notion ... Decide before trusting any ratio under 3x."

**Expected:** that guidance to be usable by an adopter: what to put in `impact_factor` for an edge where PIRs say "65% of requests failing" but finance says far less value was lost.

**What happened:** After setting factors from PIR percentages (auth 0.65, cache 0.8, scheme severity 0.3), `python3 -m core.backtest_cli out/registers` returned FAILED. Against the PIR totals: ledger 29.5M vs ~23M (1.3x), cache 53.9M vs ~33M (1.6x, but 2.77x on my top-3-only actuals), auth 26.4M vs ~6.7M (3.9x), scheme 13.2M vs ~0.83M (16x). The README's retry explanation matches, but the register definition ("fraction lost after retries") conflicts with what a PIR reports (share of requests failing at the time). Nothing tells me which to enter; the PIR number is what I have. I did not tune factors to pass, because the tolerance was declared first.

**What I did instead, if anything:** Left the factors at PIR values, left the gate locked.

**Why it matters for someone in my role:** I can't tell my director whether the over-estimate is my data or a known model gap. The honest answer is "the tool can't give a number yet", and the README should say how to get past that.
