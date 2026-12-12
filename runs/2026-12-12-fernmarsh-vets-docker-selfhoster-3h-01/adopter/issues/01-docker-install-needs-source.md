---
name: Field test finding
title: "[fieldtest] Docker install only works from a source checkout; compose file would not survive a reboot"
labels: fieldtest
---

**Kind:** bug

**Run:** run `2026-12-12-fernmarsh-vets-docker-selfhoster-3h-01`, persona `docker-selfhoster-3h`, company `fernmarsh-vets`, surfactor `b2b75a2227f8a3157ae745714a2fcb2fbff266fb`

**Following:** README, Install, **Docker**: `docker compose up -d --build` builds the image ... and keeps the DB in the `surfactor_db` volume (see docker-compose.yml)

**Expected:** To run the released v0.10.0 in Docker from the release page (binary + reporters zip), with a compose file that restarts after the host reboots.

**What happened:** The release downloads contain only `surfactor-linux-amd64` and the reporters zip: no Dockerfile or compose file. The one in the repo builds from source (`FROM golang:1.26-alpine`, `COPY . .`), which needs the Go source tree and a pull of a Go image. Its service has `restart: on-failure`, which does not bring a cleanly stopped container back after the host or Docker daemon restarts. It also has no `SURFACTOR_WRITE_TOKEN` line, so copying it gives a board anyone on the LAN can edit, and the Security section is a separate part of the README.

**What I did instead, if anything:** Wrote my own 6-line Dockerfile (alpine + the downloaded binary) and a compose file with `restart: unless-stopped` and the token passed from a 600-mode .env. `docker restart` kept the data.

**Why it matters for someone in my role:** The ticket needs a board that is up after the admin box reboots and that reception can't edit. Following the README Docker line literally gives neither, and nothing tells a binary-only user that.
