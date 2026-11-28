---
name: Field test finding
about: A problem met while setting blast-radius up at a company, following the written path
title: "[fieldtest] Calibrating on the only incident of a mechanism makes the gate unsatisfiable, and the README does not say so"
labels: fieldtest
---

**Kind:** feature request

**Run:** `2026-11-28-toy-gateway-sre-lead-4h-03` — persona `sre-lead-4h`, company `toy-gateway` seed `20261008` (supaverse `0.1.1`), blast-radius `b418d80a7d33b9aaacb1cd84ff7311e2a551cb78`

**Following:** README "Your own registers", step: "Calibrate on one incident, validate on the others."

**Expected:** Following that advice with 4 PIRs leaves a path to a passing backtest, or the README tells me before I calibrate that it will not.

**What happened:** I have 4 incidents: one soft-edge (auth, the only `partial`), one shared-infrastructure, one hard chain, one third-party (`reference`). The auth edge had no measured factor, so I ran `python3 -m core.calibrate_cli registers --incident inc-0001 --edge 'api-edge->auth'` (factor 0.1652) and marked inc-0001 `used_for_calibration`. The backtest then said:
`- 2 validation incident(s), tolerance requires 3 (2 used for calibration or kept as reference do not count)`
`- no validation incident exercises mechanism 'partial'`
Prospective mode stays locked. The README does not say that calibrating on the only incident of a required mechanism removes that mechanism from the gate. The only ways out are more incidents (none available today) or loosening `min_incidents`/`required_mechanisms` after seeing this, which the README says not to do.

**What I did instead, if anything:** Left the tolerance as declared and reported that the tool cannot give a gated number yet.

**Why it matters for someone in my role:** I have only four PIRs. I need to know before calibrating whether my incident set can ever pass, and what to go find (a second soft-edge incident) rather than discovering it after the fact. A preflight line from `calibrate_cli` ("this leaves N validation incidents and no `partial`") would do.
