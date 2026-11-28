---
name: Field test finding
about: A problem met while setting blast-radius up at a company, following the written path
title: "[fieldtest] README calibrate example: unquoted api-edge->auth is a shell redirect"
labels: fieldtest
---

**Kind:** bug

**Run:** run `2026-11-13-toy-gateway-sre-lead-4h-02`, persona `sre-lead-4h`, company `toy-gateway` seed `20261008` (supaverse `0.1.1`), blast-radius `8f4ec06f4ba505d4005d6f086baf1743b8d4c391`

**Following:** README, "Things the example does not make obvious" > "From a PIR share to a factor", step: `python3 -m core.calibrate_cli <your-registers> --incident inc-001 --edge api-edge->auth`

**Expected:** Pasting the command with my own ids works.

**What happened:** I did not run it as written. Reading it, bash would parse `->auth` as `-` plus a redirect `>auth`, so the argument would be `api-edge-` and output would go to a file called `auth`. I quoted it before running (not observed failing).

**What I did instead, if anything:** Quoted it: `--edge "api-edge->auth"`.

**Why it matters for someone in my role:** The calibration step is the one the README tells me to use instead of guessing factors; a silent failure there sends me back to guessing, and it drops a stray file into the checkout.
