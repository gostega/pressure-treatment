# Docker one-shot

```
Dockerfile     the reporters in an image, no pip install, ENTRYPOINT python3
compose.yaml   one service per node, restart: "no", schedule from the host
```

A reporter is a program that runs for half a second and exits. In Docker that
means a **one-shot container**, not a long-running one — and the schedule stays
on the host, because compose has no timer.

## Build and prove it

```sh
# from the repo root
docker build -f reporters/wrappers/docker/Dockerfile -t surfactor-reporters:local .

docker run --rm --env-file /etc/surfactor/default.env \
  -e SURFACTOR_NODE=17 -e SURFACTOR_REPORTED_BY=docker-mail587 \
  surfactor-reporters:local /opt/surfactor/python/check_tcp_port.py mail01 587
echo $?      # 0 up · 1 down · 2 degraded · 3 unknown
```

or, with compose:

```sh
docker compose -f reporters/wrappers/docker/compose.yaml run --rm mail-587
```

`check_tcp_port.py mail01 587` is the worked example because **TASK-95's DNS
reporter is not on this branch yet**. When it lands it is one more file in the
same image and a different `command:`.

## The schedule

The host's timer runs the container. With the systemd template in
[`../systemd/`](../systemd/), the instance env file is the whole of it:

```
SURFACTOR_CHECK=/usr/bin/docker compose -f /opt/surfactor/compose.yaml run --rm --quiet-pull mail-587
```

`docker compose run` exits with the container's own code, so the check's verdict
still reaches `systemctl status` and the journal.

**Do not reach for `restart: unless-stopped`.** On a container that exits in half
a second it is a busy loop: hundreds of reports a minute, a node flagged
contested against itself, and a surfactor instance doing nothing else. That is
why `restart: "no"` is written out explicitly in the compose file rather than
left to the default — it is the line someone will otherwise "fix".

## What bites here

**The container's network is not the host's.** A check that asks *can I reach
mail01 on 587* answers a question about the container's network namespace. For
most targets that is the same answer; for anything about the host's own view —
its resolver, its default route, a service on the host itself — it is not, and
the node's claim quietly stops matching what the check measures. `network_mode:
host` where that matters.

**A missing binary is grey, and that is the point.** Build the image without the
`apk add bash curl` line and then run a bash reporter: it reports `unknown`, not
`down`, because a check that could not run has no opinion about the service
([`../../CONTRACT.md`](../../CONTRACT.md)). A half-built image greys a lamp
instead of reddening it, which is the behaviour you want from a mistake nobody
noticed.

**Nothing in the image knows the token.** It comes from `--env-file` at run
time, from a file that is `0640 root:root` on the host. Never `ENV
SURFACTOR_WRITE_TOKEN=` in a Dockerfile: that value is in the image, in every
layer cache and in every registry it is pushed to.

## expect_every

**Interval × 3**, plus however long the check can legitimately take
([`../../CONTRACT.md`](../../CONTRACT.md)) — the interval being the host timer's,
not anything in this directory:

| Host timer | `expect_every` |
|---|---|
| 60 s | 180 |
| 2 min | 420 |
| 5 min | 900 |
| 15 min | 2700 |

Add the container start-up to the slack if the image is large or the host is
busy: a cold `docker run` on a loaded box can take a couple of seconds before
the check even begins, and `expect_every` is a deadline surfactor uses exactly
as given.
