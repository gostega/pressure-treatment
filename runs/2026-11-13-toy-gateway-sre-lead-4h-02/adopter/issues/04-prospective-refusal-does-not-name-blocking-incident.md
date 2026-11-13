---
name: Field test finding
about: A problem met while setting blast-radius up at a company, following the written path
title: "[fieldtest] Prospective output for a blocked run: no way to get even a labelled upper-bound per-hour figure"
labels: fieldtest
---

**Kind:** feature request

**Run:** run `2026-11-13-toy-gateway-sre-lead-4h-02`, persona `sre-lead-4h`, company `toy-gateway` seed `20261008` (supaverse `0.1.1`), blast-radius `8f4ec06f4ba505d4005d6f086baf1743b8d4c391`

**Following:** README: "Prospective mode is refused until the backtest has passed" and "The tool cannot give a number yet, because X is what to tell whoever asked"

**Expected:** A refusal that also says which incidents blocked it.

**What happened:** `python3 -m core.exposure_cli ../out/registers --service router --prospective --metric attempted_value_minor_units` printed only: "refused: prospective mode is locked until a retrospective backtest passes its declared tolerance (backtest_result.json does not record a pass)". It does not name the failing incident (inc-0004) or point at backtest_result.json fields.

**What I did instead, if anything:** Re-read the backtest output to find the reason.

**Why it matters for someone in my role:** I am asked to tell a director why there is no number; the refusal should carry the why.
