---
name: Field test finding
about: A problem met while setting blast-radius up at a company, following the written path
title: "[fieldtest] Incident `mechanism` values are not defined anywhere I was allowed to look"
labels: fieldtest
---

**Kind:** feature request

**Run:** `2026-11-28-toy-gateway-sre-lead-4h-03` — persona `sre-lead-4h`, company `toy-gateway` seed `20261008` (supaverse `0.1.1`), blast-radius `b418d80a7d33b9aaacb1cd84ff7311e2a551cb78`

**Following:** README "Your own registers" table (`incidents.json`) and `schema/incidents.schema.json`, step: fill in `incidents.json`.

**Expected:** A definition of each `mechanism` value (`single_hop`, `partial`, `shared_infrastructure`, `total`, `boundary`, `other`) so I can classify my PIRs.

**What happened:** The schema lists the enum with no descriptions; the README defines `boundary` only. The tolerance can require specific mechanisms, so the label decides whether the gate passes. For inc-0001 (auth fully down, but the dependent edge only partly failing) I chose `partial`, and for the ledger incident `single_hop` (the ledger is two hops from api-edge), by reading the acme example. `total` was equally plausible for both. A wrong label silently changes the gate outcome.

**What I did instead, if anything:** Copied the acme example's labelling and noted my reasoning in each incident's `notes`.

**Why it matters for someone in my role:** I would be choosing the label that makes the gate easier or harder without being able to tell which is honest.
