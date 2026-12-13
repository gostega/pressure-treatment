# systemd — running a reporter on a timer

Two flavours of the same pattern live here, and they share the four decisions
below. **Per-user units** (`surfactor-report@`, `install.sh`) need no root and
are what runs six reporters against the dev board today — start there.
**System-wide units** (`surfactor-reporter@`, `/etc/surfactor/*.env`) are for a
host that should keep reporting with nobody logged in and no linger to think
about — a jump box, a monitoring VM.

| | per-user | system-wide |
|---|---|---|
| unit template | `surfactor-report@.service` / `.timer` | `surfactor-reporter@.service` / `.timer` |
| where | `~/.config/systemd/user/` | `/etc/systemd/system/` |
| env | `~/.config/surfactor-reporters/{env,checks/<name>.env}` | `/etc/surfactor/{default,<name>}.env`, `0640 root:surfactor` |
| runs as | you | the `surfactor` system user |
| survives logout | only with `loginctl enable-linger` | yes |
| installer | `./install.sh` (`--list`, `--uninstall`) | the `install` lines below |

---

## Per-user units — the worked wrapper (running on jdebian)

A reporter is a *check*. Something has to run it on a schedule, hand it its
environment, and keep the token off the command line. On a Linux host that is a
systemd timer, and this directory is the whole pattern — **running for real** on
jdebian against the dev board, not a sketch of one.

```
surfactor-report@.service   the template unit: one file, any number of reporters
surfactor-report@.timer     ticks it every minute (drop-in for a slower one)
install.sh                  installs, lists and removes the whole set
flapping-demo.sh            a deliberate flapper for demos — NOT a reporter
```

```bash
./install.sh              # install the units and enable the timers
./install.sh --list       # what is installed, and what each last returned
./install.sh --uninstall  # stop, disable and remove all of it
```

### The four decisions worth copying

**1. User units, never root.** `systemctl --user`, files under
`~/.config/systemd/user/`, running as you. A reporter makes an outbound HTTP
call and runs a check; it needs no privilege it does not already have, and
giving one root because "it is a monitoring agent" is how monitoring becomes the
largest attack surface on the estate. Where a check genuinely needs a
capability — `dhcp-lease.sh` building a raw DHCP packet — give **the binary**
that capability with `setcap cap_net_raw+ep /usr/bin/dhcping` and leave the unit
alone.

The price of user units is **linger**. Without `loginctl enable-linger $USER`
the timers stop when your session ends, and the board shows six nodes going
stale for a reason that has nothing to do with the services they watch.
`install.sh` warns when linger is off; it does not enable it, because that is a
system-level change and this installer deliberately makes none.

**2. One template, one env file per check.** The instance name after the `@`
selects `~/.config/surfactor-reporters/checks/<name>.env`, which carries
`SURFACTOR_NODE`, the path to the reporter, and whatever that reporter's own
header documents. Adding a reporter is adding one file and enabling one timer.
Nothing is duplicated, and there is no unit to edit when a node id changes.

**3. The token is in exactly one file, and it is not in this repository.**
`~/.config/surfactor-reporters/env`, mode 600, read by every instance as the
*first* `EnvironmentFile`. Not in a unit, not in the instance file, and never as
an argument — arguments are in `ps`, in the journal's `ExecStart=` line, and in
anything that logs its own command line
([`../../CONTRACT.md`](../../CONTRACT.md) §Secrets come from the environment).
`install.sh` **refuses to run** without that file rather than creating one,
because a reporter set that quietly reports nowhere is worse than none: every
node goes stale and nobody knows why.

The instance file is the *second* `EnvironmentFile`, so it overrides the shared
one. That is how each timer gets its own `SURFACTOR_REPORTED_BY`
(`jdebian-internal-dns`, not just `jdebian`) — which is what makes a
**contested** node diagnosable instead of baffling if two of them ever end up on
one lamp.

**4. The exit code is left alone.** No `SuccessExitStatus`, no `Restart`. The
reporter exits with the check's own code (`0` up, `1` down, `2` degraded, `3`
unknown), so `systemctl --user status surfactor-report@internal-dns` says what
the check said. **The consequence to expect: a node that is legitimately `down`
shows as `failed` in `list-units`.** That is the design and not a fault — and it
is worth saying out loud, because the reflex on seeing a red unit is to "fix"
it by widening the success set, which throws away the only signal the scheduler
carries.

Retrying would be worse than useless: it would report the same state twice and
tell the board nothing it does not already know.

### Setting the timer is only half of it

The other half is on the **node**, and no unit file can do it for you:

```bash
curl -X PATCH -H 'Content-Type: application/json' \
     -H "Authorization: Bearer $SURFACTOR_WRITE_TOKEN" \
     -d '{"expect_every": 180}' "$SURFACTOR_URL/api/nodes/$SURFACTOR_NODE"
```

A one-minute timer pairs with `expect_every: 180` — two missed runs before
surfactor tells anyone the reporter has stopped
([`../../CONTRACT.md`](../../CONTRACT.md) §Pair every reporter with
`expect_every`). Without it, **a timer that dies leaves a green lamp lit by
nothing at all**, which is the failure monitoring exists to prevent arriving
through the monitoring. `install.sh` does this as its last step, and says so per
node, precisely so that nobody has to remember it.

`--uninstall` deliberately leaves `expect_every` in place. The nodes then go
stale and grey, which is correct: the reporters really have stopped.

### A different interval for one check

A drop-in on the template timer, not a second timer file:

```bash
mkdir -p ~/.config/systemd/user/surfactor-report@slow-check.timer.d
printf '[Timer]\nOnUnitActiveSec=15min\n' > \
    ~/.config/systemd/user/surfactor-report@slow-check.timer.d/interval.conf
systemctl --user daemon-reload
```

…and then set that node's `expect_every` to match the **new** interval.
`install.sh` does exactly this for `flapping-demo`, which ticks every two
minutes against an `expect_every` of 360.

### What is running here

Six timers on jdebian, feeding the dev board at `http://localhost:8434`. Five of
them are real checks against real things on this host; the sixth is the demo
flapper. The `CHECKS` array at the top of `install.sh` is the whole
configuration, and the node ids in it are this board's — change those first on
any other instance. The deployment, and how to stop it, is written up in the
vault at `APPDEV/Surfactor/Working notes/Dev reporters on jdebian 2026-09-07.md`.

`flapping-demo.sh` alternates `up` and `degraded`, **never `down`**, and that is
not fastidiousness: a product whose one promise is *"if it says down, it is
really down"* should not ship a script whose job is to lie about it, because
somebody will eventually point it at a real node.

### Where the other wrappers go

This is the systemd row of TASK-98. The Windows Scheduled Task, Kubernetes
`CronJob`, Docker one-shot and GitHub Actions rows are still to be written; each
check script's header carries the `schtasks` or crontab line that gets one going
in the meantime.

| Wrapper | For | State |
|---|---|---|
| `systemd/` | Linux, `EnvironmentFile=`, user units | **shipped, and running** |
| `ScheduledTask.xml` + `Register-SurfactorTask.ps1` | Windows Task Scheduler, as a service account | to write |
| `cronjob.yaml` | Kubernetes `CronJob`, token in a `Secret` | to write |
| `docker-run.sh` | a one-shot container, `--env-file` | to write |
| `github-actions.yml` | the deploy-window pattern — `unknown` while deploying, `up` after smoke tests | to write |


---

## System-wide units — one templated unit under /etc

One templated unit runs every reporter on the host. The instance name picks the
env file; the env file names the node and the check.

```
/etc/systemd/system/surfactor-reporter@.service   the unit template
/etc/systemd/system/surfactor-reporter@.timer     the schedule template
/etc/surfactor/default.env                        URL + token, shared   0640 root:surfactor
/etc/surfactor/mail-587.env                       node id + the check   0640 root:surfactor
```

### Install

```sh
## a user with no reason to be able to do anything else
useradd --system --no-create-home --shell /usr/sbin/nologin surfactor

## the reporters themselves
install -d -m 0755 /opt/surfactor
cp -r reporters /opt/surfactor/

## the environment, readable by that user and nobody else
install -d -m 0750 -o root -g surfactor /etc/surfactor
install -m 0640 -o root -g surfactor default.env.example /etc/surfactor/default.env
install -m 0640 -o root -g surfactor mail-587.env.example /etc/surfactor/mail-587.env
$EDITOR /etc/surfactor/default.env /etc/surfactor/mail-587.env

## the units
install -m 0644 'surfactor-reporter@.service' 'surfactor-reporter@.timer' /etc/systemd/system/
systemctl daemon-reload
systemctl enable --now surfactor-reporter@mail-587.timer
```

Prove it before you walk away:

```sh
systemctl start surfactor-reporter@mail-587.service   # run it once, now
journalctl -u surfactor-reporter@mail-587.service -n 20
systemctl list-timers 'surfactor-reporter@*'
```

The journal line to look for is `surfactor: node 17 -> up`. A line saying
`not delivered` means the check ran and the board was unreachable — which is
deliberately not a failure of this unit (CONTRACT.md: never fail your own job
because the board is down).

### The worked example

`SURFACTOR_CHECK=/opt/surfactor/reporters/python/check_tcp_port.py mail01 587` —
the Python TCP-port reporter, because **TASK-95's DNS reporter is not on this
branch yet**. When it lands, change that one line in the instance env file;
nothing else here moves.

Every reporter in `reporters/bash` and `reporters/python` is a complete reporter
that sends its own report, so `SURFACTOR_CHECK` names it directly. Do **not**
wrap one in `report.sh` — that would report twice, and two reports a second
apart from the same host is how a node ends up marked contested.

### expect_every

**Interval × 3**, plus however long the check can legitimately take. Set it on
the node once, and the board tells you when this timer stops instead of showing
a green lamp lit by a unit that has been failing to start since the last kernel
upgrade:

```sh
curl -X PATCH -H 'Content-Type: application/json' \
  -d '{"expect_every": 180}' "$SURFACTOR_URL/api/nodes/17"
```

| `OnUnitActiveSec` | `expect_every` |
|---|---|
| `60s` | 180 |
| `2min` | 420 |
| `5min` | 900 |
| `15min` | 2700 |
| daily | 93600 (26 h — one missed night, not one late start) |

The template's own interval is 60s. Override it per instance rather than copying
the file:

```sh
systemctl edit surfactor-reporter@backup-result.timer
## [Timer]
## OnUnitActiveSec=
## OnUnitActiveSec=15min
```

### Two things that bite

**A `down` check leaves a failed unit.** The reporter exits with the check's own
code (0 up, 1 down, 2 degraded, 3 unknown) so `systemctl status` says what the
check said — which also means `systemctl --failed` lists every node that is
currently down. That is usually what you want on the host; where it feeds an
alerting rule of its own, `SuccessExitStatus=0 1 2 3` in the unit turns it off,
at the price of the local signal.

**A hung check does not stack up.** `Type=oneshot` means the timer will not start
a second run while the first is active, and `TimeoutStartSec=60` bounds how long
that can be. A killed run reports nothing, the node goes stale, and stale is
grey — the honest outcome for a check that never reached a verdict.

### Not the same thing as the dev instance's own units

If you are looking for how the surfactor **service** is run under systemd on a
box here, that is elsewhere. This directory is the example wrappers that ship to
users, templated by instance, and nothing in it is specific to any of James's
hosts.
