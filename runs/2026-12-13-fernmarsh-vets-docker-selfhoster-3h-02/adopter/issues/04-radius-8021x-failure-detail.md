---
name: Field test finding
---

**Kind:** feature request

**Run:** run `2026-12-13-fernmarsh-vets-docker-selfhoster-3h-02`, persona `docker-selfhoster-3h`, company `fernmarsh-vets`, surfactor `b2b75a2227f8a3157ae745714a2fcb2fbff266fb`

**Following:** reporters/bash/radius-8021x.sh header: 'Set DOT1X_CA_CERT ... if you want the check to mean the second thing'

**Expected:** When DOT1X_CA_CERT is set and fails, a message that says whether the server certificate was rejected or the credentials were.

**What happened:** With DOT1X_CA_CERT=company-ca.crt and DOT1X_USER=labuser the script prints 'authentication FAILED against 172.28.0.12 (server replied; check the policy, the account or the server certificate)' and would report down. Without the CA setting the same user gets SUCCESS. Same message for a wrong user such as labuser@lab.test (RADIUS user list is not the domain's, so the bare name is the right one).

**What I did instead, if anything:** Ran without DOT1X_CA_CERT (so the check accepts any server cert, which the header warns about) and noted the gap in the report.

**Why it matters for someone in my role:** A red Wi-Fi lamp on the front desk screen caused by a certificate-trust mismatch looks the same as 'nobody can log in'. A one-line reason from eapol_test output would tell me where to look. Also the check turns red rather than grey on a bad-cert config I set up myself.
