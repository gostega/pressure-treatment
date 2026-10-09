---
title: "[fieldtest] README has no steps for building incidents.json / tolerance / validating registers for your own company"
labels: fieldtest
---
**Kind:** feature request

**Run:** run `2026-10-09-toy-gateway-sre-lead-4h-01`, persona `sre-lead-4h`, company `toy-gateway` seed `20261008` (supaverse `0.1.1`), blast-radius `50736708620cdfb757ef1232e7e833fff0fbe481`

**Following:** README "Try it" and "What exists"; `docs/DESIGN.md` "Bootstrap as staged discovery"

**Expected:** after the acme example, a short "now do it for your company" path: which files you must write beyond the four registers (`incidents.json`, `backtest_tolerance.json`), that `backtest_cli` writes the gate file, and a command to validate hand-written files against `schema/`.

**What happened:** README says the bootstrap skills (stages 0-8) do not exist yet and the stage list is only in DESIGN.md. I found `incidents.json` and `backtest_tolerance.json` by copying the acme example's file names. There is no validator CLI; `tests/test_schemas.py` is the only schema check, so I wrote my own jsonschema script. Related: in the company export the `api-edge -> auth` edge carries "measured at about 65 percent" only in `notes`, with no `impact_factor`; the engine would silently use 1.0. Nothing in the README or schema says notes are not read, nor that a missing `impact_factor` defaults to 1.0 for an edge already known to be partial (the schema default is only in DESIGN.md prose). The derive/exposure CLIs gave no warning about edges whose notes mention a percentage.

**What I did instead, if anything:** Copied the acme layout, wrote my own validator, set `impact_factor` by hand from the PIR figures.

**Why it matters for someone in my role:** Without it I cannot tell whether a bad number is my setup or the tool.
