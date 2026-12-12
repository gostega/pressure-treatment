---
name: Field test finding
title: "[fieldtest] kerberos-kinit.sh only takes a keytab; the monitoring account sheet has a password"
labels: fieldtest
---

**Kind:** feature request

**Run:** run `2026-12-12-fernmarsh-vets-docker-selfhoster-3h-01`, persona `docker-selfhoster-3h`, company `fernmarsh-vets`, surfactor `b2b75a2227f8a3157ae745714a2fcb2fbff266fb`

**Following:** docs/reporters.md → `bash/kerberos-kinit.sh` ('Is the KDC issuing Kerberos tickets?'); header says 'AD_KEYTAB required'

**Expected:** A way to run the check with a monitoring user's password, or a short recipe for making a keytab from one.

**What happened:** The company gave a user and password (`labuser`, no keytab; creating one needs domain admin or ktutil with the right salt). `AD_KEYTAB` is required and the header's recipe uses `ktpass` on a DC.

**What I did instead, if anything:** Wrote a 10-line `etc/kdc-check.sh` that pipes the password to `kinit` and maps results by hand: 0 on ticket, 1 on 'Password incorrect' / 'Preauthentication failed' / 'Client not found', 3 otherwise. Plugs into `report.sh` unchanged.

**Why it matters for someone in my role:** Most small sites have passwords, not keytabs. Writing my own mapping risks getting the down-vs-unknown rule wrong, and I am the one who has to decide what goes red.
