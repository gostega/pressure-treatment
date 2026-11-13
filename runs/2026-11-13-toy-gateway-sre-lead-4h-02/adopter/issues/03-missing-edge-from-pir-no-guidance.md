---
name: Field test finding
about: A problem met while setting blast-radius up at a company, following the written path
title: "[fieldtest] No documented step for a PIR that shows an impaired service with no edge in the dependency map"
labels: fieldtest
---

**Kind:** feature request

**Run:** run `2026-11-13-toy-gateway-sre-lead-4h-02`, persona `sre-lead-4h`, company `toy-gateway` seed `20261008` (supaverse `0.1.1`), blast-radius `8f4ec06f4ba505d4005d6f086baf1743b8d4c391`

**Following:** README "Your own registers" (service_dependencies.json row) and the PIR actions "Dependency map to be checked against what the on-call saw impaired"

**Expected:** Guidance on turning "the on-call saw router impaired when scheme.network degraded" into a dependency row (kind, impact_factor, source/confidence value for a PIR citation), and on whether doing so before the backtest is tuning.

**What happened:** The exported map has no router -> scheme.network edge, so inc-0004 predicted 0 and ranked nothing. I added one (kind service_call, factor 1, source document, confidence asserted, citing inc-0004) and the prediction became 11.0M vs 0.83M actual (13.28x). I could not find where the allowed `source` and `confidence` values for a PIR-derived edge are documented; I guessed from the schema enums in schema/service_dependencies.schema.json.

**What I did instead, if anything:** Added the edge and noted the provenance in `notes`.

**Why it matters for someone in my role:** If the edge is wrong, or right but the factor semantics differ (README says per-attempt versus after-retry loss), the figure for any change touching router is untrustworthy, and I cannot tell which from the docs.
