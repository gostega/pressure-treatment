---
name: Field test finding
labels: fieldtest
---

# [fieldtest] smtp-auth.sh reports a refused login as unknown, never down

**Kind:** bug

**Run:** run `2026-12-13-fernmarsh-vets-sre-buyer-3h-02`, persona `sre-buyer-3h`, company `fernmarsh-vets`, surfactor `b2b75a2227f8a3157ae745714a2fcb2fbff266fb`

**Following:** `docs/reporters.md` index row "Will submission accept a real login" and the header of `reporters/bash/smtp-auth.sh`, step: "`down` 535 (or 534/538). The server ran the authentication and refused it."

**Expected:** with a wrong password for `labuser` against `mail.lab.test:587`, the reporter says `down` (exit 1) with the 535 text.

**What happened:**
```
SMTP_PASSWORD=bad SMTP_HOST=mail.lab.test SMTP_USER=labuser SMTP_STARTTLS=off reporters/bash/smtp-auth.sh
smtp-auth: no AUTH verdict in the reply (swaks exit 28): === Connection closed with remote host.
exit 3  -> reported "unknown"
```
Run by hand, swaks prints the refusal as `<** 535 5.7.8 Error: authentication failed: authentication failure`. The script's redaction filter (line 188, `grep -E '^(<-|\*\*\*|===)'`) keeps `<-`, `***` and `===` lines but not swaks' `<**` marker for error replies, so the 535 is thrown away before `smtp_auth_verdict` looks for it. A 535 can therefore never be seen; the `down` branch is dead code on a real swaks.

**What I did instead, if anything:** kept a local copy (`/work/out/reporters/smtp-auth.sh`) with the filter changed to `'^(<-|<\*\*|\*\*\*|===)'`. Bad password then gives `REFUSED ... 535` exit 1; good password still gives exit 0. The 4xx branch has the same problem (`<**` as well).

**Why it matters for someone in my role:** this is the check that says "email out is broken because logins are refused". As shipped, a dead SASL back end shows grey, and a grey stop does not change the path colour (the rollup is "any up → up"), so the board stays green while nobody can send mail. That is the opposite of what the header promises, and it only shows when you test the failure, which the docs never ask you to do.
