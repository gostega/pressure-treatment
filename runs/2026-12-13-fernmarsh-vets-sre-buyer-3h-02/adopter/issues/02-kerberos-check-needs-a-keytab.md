---
name: Field test finding
labels: fieldtest
---

# [fieldtest] No Kerberos reporter for a monitoring account that has only a password

**Kind:** feature request

**Run:** run `2026-12-13-fernmarsh-vets-sre-buyer-3h-02`, persona `sre-buyer-3h`, company `fernmarsh-vets`, surfactor `b2b75a2227f8a3157ae745714a2fcb2fbff266fb`

**Following:** `docs/reporters.md` row "Is the KDC issuing Kerberos tickets?" → `reporters/bash/kerberos-kinit.sh`, step: "asks for a real ticket-granting ticket with a keytab". Company `accounts.md` gives `labuser@LAB.SURFACTOR.TEST` with a password only.

**Expected:** a shipped way to check "a real user gets a ticket" with a username and password from the environment, as `smtp-auth.sh`, `imap_login.py` and `radius-8021x.sh` do.

**What happened:** `kerberos-kinit.sh` requires `AD_KEYTAB`; with none it returns `unknown` ("AD_PRINCIPAL and AD_KEYTAB must be set"). Making a keytab means `ktpass`/`adcli` on the domain controller, which the contractor's note says is not ours to change. No password variant is shipped or mentioned.

**What I did instead, if anything:** wrote `/work/out/reporters/kinit-password.sh`: the same exit-code mapping, password fed to `kinit` on stdin from `AD_PASSWORD`. One gap: Samba's wrong-password message is `Password incorrect while getting initial credentials`, which is not in the shipped list of "refused" texts. My first run classified it as unclassified/`unknown` until I added it. A keytab-less check would hit this too.

**Why it matters for someone in my role:** I had to write and test my own check for the most important service on the board ("domain login"), when the point of the examples is not to write from scratch. The untested part (wrong-password wording) would have left a dead domain login grey.
