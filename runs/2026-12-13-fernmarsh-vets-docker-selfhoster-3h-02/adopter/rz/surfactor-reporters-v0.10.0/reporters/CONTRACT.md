# The reporter contract

Every example in `reporters/` honours this. It is short on purpose: a reporter you
cannot read in two minutes is one nobody will trust with a red lamp.

## One call

```
PATCH {SURFACTOR_URL}/api/nodes/{SURFACTOR_NODE}/{state}
      X-Reported-By: {reporter}
      Authorization: Bearer {SURFACTOR_WRITE_TOKEN}   # only when the instance has one
```

No body. The state is the last path segment. The call is idempotent, costs
about 10 ms, and answers `200` with the node as JSON (or `400` for an invalid
state, `404` for an unknown node, `401` when a write token is required and
missing).

`X-Reported-By` is who is speaking — a host name, a task name, `nps01-task`.
It shows on the node card and in the panel, and it is what makes a **contested**
node (two reporters fighting over one node) diagnosable instead of baffling.
Send it always. `?by=` is the fallback where a tool cannot set a header.

## Four states, and the one rule

| Report | Meaning | Send when |
|---|---|---|
| `up` | checked, passed | the thing works |
| `degraded` | checked, and something is going wrong that may take the path down | the early sign of a failure you expect to develop — on the fallback link, queue climbing, one of two controllers gone, disk nearly full |
| `down` | checked, failed | it does not work |
| `unknown` | **could not check** | the probe errored, a dependency the probe itself needed was unreachable, credentials expired, the thing is mid-deploy |

**The rule: a reporter reports `unknown`, never `down`, when it could not run its
check.** Surfactor's whole promise is that a red lamp traces to a reporter that
checked and failed — *"if surfactor says it's down, it is really freaking
down"* ([spec §0](../spec.md)). A probe that could not run has no opinion about
the service, and saying `down` on its behalf is the one failure mode the product
does not accept. Grey costs you a board that admits ignorance; red costs you the
board's credibility.

Corollaries every reporter here implements:

- `radclient` missing, `pwsh` module not installed, the check script not
  executable, the check timing out before it reached a verdict, an unhandled
  exception → **`unknown`**.
- The *service* refusing, rejecting, resetting or answering wrongly →
  **`down`**. That is a check that ran.
- `degraded` is asserted by you, never computed by surfactor. It holds no
  thresholds, owns no probes, and will not derive amber from anything.

## Exit codes

Both directions use the same four numbers, so a check plugs into a reporter and
a reporter plugs into a scheduler without a translation table:

| Code | Means | State |
|---|---|---|
| `0` | passed | `up` |
| `1` | failed | `down` |
| `2` | passed, but going wrong | `degraded` |
| `3` | could not check | `unknown` |
| anything else (`126`, `127`, `124`, a signal, …) | the check did not reach a verdict | `unknown` |

A check writes one of those. A reporter maps it to a state, sends it, and then
**exits with the same code**, so `systemctl status`, Task Scheduler's *Last Run
Result* and a CronJob's pod status all say what the check said. Add `|| true` in
a crontab if you would rather not have mail about a `down`.

**Never fail your own job because the board is unreachable.** A report that
cannot be delivered is logged on stderr and changes nothing else — not the exit
code, not the host job. The board will show the node going stale, which is
exactly the right outcome.

## Pair every reporter with `expect_every`

Surfactor notices when a reporter stops, but only if you tell it how often to
expect one:

```bash
curl -X PATCH -H 'Content-Type: application/json' \
  -d '{"expect_every": 180}' "$SURFACTOR_URL/api/nodes/$SURFACTOR_NODE"
```

**`expect_every` = your interval + slack.** It is a deadline, not a schedule:
surfactor uses the number exactly as given and adds no hidden grace, because
quietly doubling your figure would be surfactor changing your mind for you.

| Interval | `expect_every` | Why |
|---|---|---|
| every 60 s | `180` | two missed runs before anyone is told |
| every 5 min | `900` | same shape |
| nightly at 02:00 | `93600` | 26 h — one missed night, not one late start |

Rule of thumb: **two or three intervals**, plus however long the check itself
can legitimately take. Too tight and you get a grey lamp every time a run is
slow; too loose and a dead reporter goes unnoticed for a shift.

Silence is `unknown` by default, and that asserts nothing. Where silence really
is the failure — a backup that did not run *is* a backup that did not happen —
declare it in advance per node with `"on_timeout": "down"`, the **dead man's
switch**. That is the one place a red lamp appears without a report behind it,
and it is red because *you* said so, ahead of time, for that node.

## Secrets come from the environment

Three variables, read from the environment, never written into the command:

| Variable | Required | What |
|---|---|---|
| `SURFACTOR_URL` | yes | base URL, e.g. `http://surfactor.internal:9090` |
| `SURFACTOR_NODE` | yes | the node id (the Nodes page shows it, `#14`) |
| `SURFACTOR_WRITE_TOKEN` | only if the instance sets one | sent as `Authorization: Bearer …` |
| `SURFACTOR_REPORTED_BY` | no | defaults to the short host name |

A token on the command line is in `ps`, in the shell history, in the crontab, in
the Task Scheduler XML and in the log line of anything that echoes its argv. Put
it in the unit's `EnvironmentFile=`, the scheduled task's account environment,
the Kubernetes `Secret`, or a root-owned `/etc/surfactor.env` sourced by the
script — and nowhere else. The same applies to whatever *your check* needs: a
RADIUS shared secret, a bind password, an API key.

The reporters here never log the token, and never echo the check's environment.

## One node, one reporter

Two reporters on one node will fight forever and neither is wrong — the last
`PATCH` wins. Surfactor will not arbitrate (it has no basis to), but it does
name it: a node changed four or more times in five minutes by two or more
reporters is marked **contested**. The fix is always the same — give the second
checker its own node, or turn it off.

And **report every run, including "still up"**. A repeat of the same state does
not reset *since when*, but it does update *last report*, which is how the board
tells a healthy service from a dead reporter.

## What an example in this directory looks like

- **One file you can read in two minutes**, plus the shared reporter it sources.
- Configuration from the environment, with sensible defaults and a comment
  saying what each variable is.
- A check that either reaches a verdict or admits it could not.
- A header comment holding the schedule it expects, the `expect_every` that
  pairs with it, and the demo-seed node it maps to.
- **If it lives outside `reporters/bash/`, it does not find `report.sh` by a
  relative path alone.** Honour `SURFACTOR_REPORT_LIB` first, then try the
  repository layout and the installed layout, and report `unknown` naming what
  you could not find. `../../bash/report.sh` is right in the repo and wrong the
  moment an installer copies the script next to `bash/` — the dev timers hit
  exactly this on 2026-09-07 (`wrappers/systemd/flapping-demo.sh` shows the
  pattern; vault `Gotchas/relative-source-paths-break-when-the-installer-copies-a-reporter`).

See [`docs/reporters.md`](../docs/reporters.md) for the index of every reporter by the
question it answers.
