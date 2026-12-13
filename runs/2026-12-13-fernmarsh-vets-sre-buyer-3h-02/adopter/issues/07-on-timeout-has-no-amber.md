---
name: Field test finding
labels: fieldtest
---

# [fieldtest] A deadline can turn silence grey or red, but not amber

**Kind:** feature request

**Run:** run `2026-12-13-fernmarsh-vets-sre-buyer-3h-02`, persona `sre-buyer-3h`, company `fernmarsh-vets`, surfactor `b2b75a2227f8a3157ae745714a2fcb2fbff266fb`

**Following:** `README.md` "Noticing when an agent stops" / "The dead man's switch", step: `{"expect_every":180,"on_timeout":"down"}`; "Managing expectations: ... a grey stop does not grey the path".

**Expected:** a way to say that a node going quiet should show up on the path without claiming the service is down.

**What happened:** `on_timeout` is `unknown` (default) or `down`. With the default, a dead cron job on the admin box leaves the other stops green and the path reads **up** (any up → up), the board only adds "N gone quiet". With `down`, a dead cron job (a fault in my probe host, not in the clinic's service) turns a healthy service red. For a reception screen neither is right.

**What I did instead, if anything:** left `on_timeout` at the default on all 14 nodes, chose deadlines of 3× the interval, and told the contractor to watch the Heartbeats page / `GET /api/heartbeats?group=quiet`.

**Why it matters for someone in my role:** the screen is for non-IT staff. If the probe host dies, the screen stays green with nobody noticing. `"on_timeout":"degraded"` would give an amber "check it" with no false red. (Docs say degraded is "asserted by you, never computed", which a declared-in-advance deadline already is for `down`.)
