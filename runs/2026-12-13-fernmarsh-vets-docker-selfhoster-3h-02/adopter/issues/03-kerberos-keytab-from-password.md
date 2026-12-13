---
name: Field test finding
---

**Kind:** feature request

**Run:** run `2026-12-13-fernmarsh-vets-docker-selfhoster-3h-02`, persona `docker-selfhoster-3h`, company `fernmarsh-vets`, surfactor `b2b75a2227f8a3157ae745714a2fcb2fbff266fb`

**Following:** docs/reporters.md and reporters/bash/kerberos-kinit.sh header, section 'The keytab'; step: 'Make a dedicated principal for the probe ... ktpass ... -out probe.keytab'

**Expected:** A route for a site that has only a test account and password (our accounts sheet gives labuser and a password; there is no domain admin to run ktpass or samba-tool).

**What happened:** AD_KEYTAB is required; the header explains ktpass/samba-tool on a DC only. Nothing about building a keytab from a known password.

**What I did instead, if anything:** Built one with ktutil (addent -password -p labuser@LAB.SURFACTOR.TEST -k 1 -e aes256-cts-hmac-sha1-96, wkt). It worked at first try, but I had to know the kvno/enctype guess. Also this stores the password-equivalent keytab on the box.

**Why it matters for someone in my role:** The person running this is rarely the domain admin. Three lines of ktutil in the header would remove a blocker, along with a note that a password change invalidates the keytab.
