# Wrappers and schedulers

The reporters in [`../bash`](../bash), [`../powershell`](../powershell) and
[`../python`](../python) are *checks*. Something has to run them on a schedule,
hand them their environment, and keep the token off the command line. That is
what is here — the same reporter run five ways, so you copy the one that matches
your estate.

| Wrapper | For | Worked example |
|---|---|---|
| [`systemd/`](systemd/) | any Linux box — two flavours: system-wide units under `/etc` (`surfactor-reporter@`), or **user** units with `install.sh` (`surfactor-report@`), which is what runs six reporters against the dev board today | `python/check_tcp_port.py mail01 587`; on the dev board, `dns-answer.sh` and five more |
| [`windows-task/`](windows-task/) | Windows Task Scheduler, under SYSTEM or a gMSA, environment in an ACL'd launcher | `powershell/Check-TcpPort.ps1` |
| [`kubernetes/`](kubernetes/) | a `CronJob`, reporter from a ConfigMap, token from a Secret | `python/check_tcp_port.py mail01 587` |
| [`docker/`](docker/) | a one-shot container, `--env-file`, schedule from the host timer | `python/check_tcp_port.py mail01 587` |
| [`github-actions/`](github-actions/) | the deploy window — `unknown` while deploying, `up` after smoke | a smoke test, not a reporter |

**The worked example is the TCP-port check**, not the DNS one: TASK-95's DNS
reporter is not on this branch yet. Every wrapper names the reporter in exactly
one place (an env file, a `command:`, a `-Reporter` argument), so swapping it is
a one-line change when the DNS reporter lands.

## The four things every one of these gets right

They are the same four everywhere, and they are why a wrapper is worth copying
rather than writing:

1. **The token comes from the environment, and the environment comes from a file
   with a mode on it.** `EnvironmentFile=` on Linux, an ACL'd `.cmd` launcher on
   Windows (Task Scheduler has no environment section), a `Secret` in Kubernetes,
   `--env-file` in Docker, an encrypted secret in Actions. Never argv, which is
   world-readable in `/proc`, visible in Task Manager, in 4688 audit events, and
   in every SIEM downstream of them ([`../CONTRACT.md`](../CONTRACT.md)
   §Secrets).
2. **A run that hangs does not stack up.** `Type=oneshot` plus
   `TimeoutStartSec`, `MultipleInstancesPolicy: IgnoreNew`,
   `concurrencyPolicy: Forbid`. The killed run reports nothing at all, the node
   goes stale, and stale is grey — the right answer for a check that never
   reached a verdict.
3. **The check's exit code survives to the scheduler.** 0 up, 1 down,
   2 degraded, 3 unknown, in both directions, so `systemctl status`, Task
   Scheduler's *Last Run Result* and a Job's pod status all say what the check
   said ([`../CONTRACT.md`](../CONTRACT.md) §Exit codes). The Kubernetes README
   has the one place this bites: a `down` check fails the Job, and a default
   `backoffLimit` then sends the same report six more times.
4. **An unreachable board never fails the host's job.** The reporters log to
   stderr and carry on. The board shows the node going stale, which is exactly
   the right outcome.

## expect_every, everywhere

Pair every wrapper with a deadline on the node, or a dead reporter leaves a
green lamp: **`expect_every` = interval × 3**, plus however long the check can
legitimately take. Surfactor uses the number exactly as given and adds no hidden
grace ([`../CONTRACT.md`](../CONTRACT.md) §Pair every reporter with
`expect_every`).

| Interval | `expect_every` |
|---|---|
| 60 s | 180 |
| 2 min | 420 |
| 5 min | 900 |
| 15 min | 2700 |
| hourly | 10800 |
| nightly | 93600 (26 h — one missed night, not one late start) |

```sh
curl -X PATCH -H 'Content-Type: application/json' \
  -d '{"expect_every": 180}' "$SURFACTOR_URL/api/nodes/17"
```

The exception is [`github-actions/`](github-actions/): a deploy pipeline is not
an interval, and its README says what to do instead.

Where silence really is the failure — a nightly backup that did not run *is* a
backup that did not happen — declare it in advance on the node with
`"on_timeout": "down"`, the dead man's switch. That is the one place a red lamp
appears with no report behind it, and it is red because you said so, ahead of
time, for that node.

**Read [`systemd/README.md`](systemd/README.md) before writing another wrapper.**
Its four decisions are not systemd-specific — never root, one token file, one
config per check, and leave the check's exit code alone so the scheduler's "last
run result" says what the check said — and every row above makes the same four
in its platform's idiom.
