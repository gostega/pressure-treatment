---
name: Field test finding
title: "[fieldtest] README cron/PowerShell snippets send no token, so they fail silently once the write token is set"
labels: fieldtest
---

**Kind:** bug

**Run:** run `2026-12-12-fernmarsh-vets-docker-selfhoster-3h-01`, persona `docker-selfhoster-3h`, company `fernmarsh-vets`, surfactor `b2b75a2227f8a3157ae745714a2fcb2fbff266fb`

**Following:** README, 'Reporter skeletons' (bash + cron) and 'Your first path in five minutes' `curl -X PATCH http://<host>:9090/api/nodes/14/up`, then 'Security and where to put it'

**Expected:** The first-use snippets to keep working after following the Security section's advice to set `SURFACTOR_WRITE_TOKEN`, or a pointer from them to it.

**What happened:** After setting the token, `curl -X PATCH localhost:9090/api/nodes/1/down` answers 401. The README's bash+cron snippet ends in `>/dev/null || true`, so copying it gives a crontab that quietly reports nothing and nodes that go grey. The shipped `report.sh` handles the token via `SURFACTOR_WRITE_TOKEN` but the paste-ready snippets don't.

**What I did instead, if anything:** Used the shipped `lib/report.sh` for every check, with the token in a 600-mode env file.

**Why it matters for someone in my role:** The ticket requires reception to view only. Anyone who does the README in order (snippets, then Security) hits this with no error to point at.
