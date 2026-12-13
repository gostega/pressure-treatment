---
name: Field test finding
labels: fieldtest
---

# [fieldtest] radius-8021x.sh: pinning the CA turns a working RADIUS server red, and the output cannot tell you which cause

**Kind:** feature request

**Run:** run `2026-12-13-fernmarsh-vets-sre-buyer-3h-02`, persona `sre-buyer-3h`, company `fernmarsh-vets`, surfactor `b2b75a2227f8a3157ae745714a2fcb2fbff266fb`

**Following:** `reporters/bash/radius-8021x.sh` header, `DOT1X_CA_CERT`: "a server certificate our CA will not validate: a real supplicant configured the same way refuses too, so nobody is getting on the network". Company `network.md` says only nginx's certificate is from the clinic CA; it is silent on RADIUS.

**Expected:** with `DOT1X_CA_CERT=/work/company/company-ca.crt` either success or a message that says the certificate was the reason.

**What happened:**
```
DOT1X_CA_CERT=company-ca.crt ... radius-8021x.sh   -> "authentication FAILED ... (server replied; check the policy, the account or the server certificate)"  exit 1 (down)
same without DOT1X_CA_CERT                        -> "PEAP/MSCHAPV2 SUCCESS"                                                     exit 0
```
Same output for a wrong password (also `down`). To find which, I had to rerun `eapol_test` by hand and read its trace. The header's claim about real supplicants is right only if the clinic's laptops pin the CA, and nothing I was given says they do.

**What I did instead, if anything:** left the CA unpinned and wrote in the node description that the check answers "does a login succeed", not "is this the right server". If the Wi-Fi profile on the laptops pins a CA, this check will not catch a certificate problem.

**Why it matters for someone in my role:** the pinned form is the one that could paint a healthy service red (if the clinic CA is not what the supplicant trusts) and the unpinned form may miss real breakage. The script could say "TLS: certificate verify failed" separately from "MSCHAPv2 refused", and the doc should say how to decide.
