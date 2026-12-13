---
name: Field test finding
---

**Kind:** bug

**Run:** run `2026-12-13-fernmarsh-vets-docker-selfhoster-3h-02`, persona `docker-selfhoster-3h`, company `fernmarsh-vets`, surfactor `b2b75a2227f8a3157ae745714a2fcb2fbff266fb`

**Following:** README Install > Docker: 'docker compose up -d --build ... (see docker-compose.yml)'; docker-compose.yml

**Expected:** A compose file I can copy that keeps the board running after the admin box reboots, and a hint about pulling an image.

**What happened:** docker-compose.yml has 'restart: on-failure', which does not bring the container back after a host/daemon reboot if it was stopped cleanly (the Docker daemon shutdown at reboot counts as a clean stop). The only image route is building from source: the first 'docker compose build' pulls golang:1.26-alpine and compiles, which took several minutes and needs internet, even though the release page ships a ready linux-amd64 binary. The image also reports version 'dev' unless --build-arg VERSION is passed, which the compose file does not mention. No mention of the write token in the compose example although the ticket needs read-only viewers.

**What I did instead, if anything:** Wrote my own compose in /work/out/deploy with restart: unless-stopped, SURFACTOR_WRITE_TOKEN from an .env file, and the same volume; confirmed docker is enabled at boot.

**Why it matters for someone in my role:** The ticket says it must survive a reboot. Copying the shipped compose as is would pass a quick check and fail on the first power cut. A compose example with unless-stopped, the token variable, and a published image (or a Dockerfile that takes the release binary) would make the README path complete.
