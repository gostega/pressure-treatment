---
name: Field test finding
labels: fieldtest
---

# [fieldtest] smtp-auth.sh default (STARTTLS=require) says "no banner" when swaks has no TLS support or the server offers no STARTTLS

**Kind:** bug

**Run:** run `2026-12-13-fernmarsh-vets-sre-buyer-3h-02`, persona `sre-buyer-3h`, company `fernmarsh-vets`, surfactor `b2b75a2227f8a3157ae745714a2fcb2fbff266fb`

**Following:** `reporters/bash/smtp-auth.sh` header: "`degraded` ... STARTTLS was required by our configuration and not offered", and `network.md`: "no TLS on submission yet".

**Expected:** with the defaults against a server with no STARTTLS, `degraded` and the message "STARTTLS required and not offered"; and a pointer to what to set for a server that really has no TLS.

**What happened:**
```
SMTP_HOST=mail.lab.test SMTP_USER=labuser SMTP_PASSWORD=... smtp-auth.sh
smtp-auth: no banner from 172.28.0.13:587 (swaks exit 10)         # unknown
swaks ... --tls   ->   *** TLS not available: requires Net::SSLeay.  Exiting
```
On this box swaks has no `Net::SSLeay`, so `--tls` aborts before connecting: the message "no banner" is wrong (the server was never contacted) and the degraded branch is unreachable. The header says `SMTP_STARTTLS=off` is "for a lab and nothing else"; the clinic's mail server has no TLS, so `off` is the only setting that works there, and nothing says what a production site in that state should do.

**What I did instead, if anything:** `SMTP_STARTTLS=off`, with the reason in the node description and the crontab. The check does send the password in clear on the LAN each minute.

**Why it matters for someone in my role:** a wrong "no banner" sends you to the mail server's firewall when the fault is a missing Perl module on the probe host. A pre-flight "swaks cannot do TLS" message (exit 3, naming the module) would be honest, and the doc should say what to do for a server that is on the to-do list for TLS.
