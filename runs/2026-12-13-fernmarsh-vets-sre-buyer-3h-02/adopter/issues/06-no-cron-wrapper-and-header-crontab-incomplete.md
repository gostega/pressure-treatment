---
name: Field test finding
labels: fieldtest
---

# [fieldtest] The crontab lines in the reporter headers cannot work as written; no cron wrapper beside systemd/windows/k8s

**Kind:** feature request

**Run:** run `2026-12-13-fernmarsh-vets-sre-buyer-3h-02`, persona `sre-buyer-3h`, company `fernmarsh-vets`, surfactor `b2b75a2227f8a3157ae745714a2fcb2fbff266fb`

**Following:** `reporters/bash/radius-8021x.sh` (and the other headers), step: "`*/5 * * * * . /etc/surfactor.env && /opt/surfactor/reporters/bash/radius-8021x.sh || true`"; `reporters/wrappers/README.md` (five wrappers, none for cron); `README.md` "bash + cron".

**Expected:** a line I can paste.

**What happened:** reading the headers against `CONTRACT.md` shows what the example leaves out. (1) A plain `NAME=value` env file is not exported by `.`, so the reporter never sees the variables unless every line is `export`. (2) `SURFACTOR_NODE` differs per check, so it cannot live in the one shared env file; the header line never sets it, nor `RADIUS_SERVER` etc. (3) Nothing says where output goes (cron mails every `down` unless redirected). (4) Reporters outside `bash/` need `SURFACTOR_REPORT_LIB` in cron's minimal environment (CONTRACT.md mentions it only for authors). None of this is hard, but each is something to rediscover for each of the 14 lines.

**What I did instead, if anything:** one `export`-style secrets file, per-line `SURFACTOR_NODE=`/`SURFACTOR_REPORTED_BY=` and check variables, output redirected to a per-check log, `|| true`. See `/work/out/reporters/crontab`.

**Why it matters for someone in my role:** a contractor taking over a small Linux estate will use cron, not systemd units with template instances. A `wrappers/cron/` with one worked line and an env-file example would be the one most readers copy.
