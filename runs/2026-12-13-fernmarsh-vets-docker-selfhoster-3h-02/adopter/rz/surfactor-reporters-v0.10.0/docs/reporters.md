# Reporters — the index

Surfactor owns no probes. Every lamp is there because something on your
infrastructure checked, reached a verdict and made one HTTP call. This page
indexes the shipped examples **by the question each one answers**, since that
is how you'll look for one.

- The rules every example honours: [`reporters/CONTRACT.md`](../reporters/CONTRACT.md).
- The shared reporters the examples source:
  [`reporters/bash`](../reporters/bash), [`reporters/powershell`](../reporters/powershell)
  and [`reporters/python`](../reporters/python). Running the Windows set, with a
  smoke test per script:
  [`reporters/powershell/README.md`](../reporters/powershell/README.md).
- Scheduling: [`reporters/wrappers`](../reporters/wrappers), the same reporter
  run five ways ([systemd timer](../reporters/wrappers/systemd/) (running for real against the dev board),
  [Windows Scheduled Task](../reporters/wrappers/windows-task/),
  [Kubernetes CronJob](../reporters/wrappers/kubernetes/),
  [Docker one-shot](../reporters/wrappers/docker/),
  [GitHub Actions](../reporters/wrappers/github-actions/)), each with the
  `expect_every` that pairs with its interval.
- Proving one against real infrastructure: [`reporters/lab`](../reporters/lab/README.md).
- Getting them onto a machine without cloning:
  [Downloading them](#downloading-them).

Nothing here is a dependency. Copy the one nearest your problem, change the
check, keep the reporting half.

## The one rule, in one line

**A reporter reports `unknown`, never `down`, when it could not run its check.**
A missing binary, an expired credential, a module that won't load, a probe that
timed out before reaching a verdict: all grey. Only a check that ran and failed
may turn a lamp red. That is spec §0 (*"if surfactor says it's down, it is
really freaking down"*) enforced in the only place it can be: the reporter.

## The reporters

Every scenario reporter is a **check** plus one of these, and they are the only
files you need to read to write your own.

| Reporter | Platform | What it gives you |
|---|---|---|
| [`reporters/bash/report.sh`](../reporters/bash/report.sh) | Linux, BSD, macOS, anything with bash 4 + curl | `surfactor_check <cmd>` — run a check, map its exit code, report, exit with the same code. Source it, or run it with a check command as arguments. |
| [`reporters/powershell/Report-Surfactor.ps1`](../reporters/powershell/Report-Surfactor.ps1) | Windows PowerShell 5.1, PowerShell 7+ | `Invoke-SurfactorCheck { … }` — run a script block returning a state (or `$true`/`$false`); anything it throws becomes `unknown`. No modules to install. |
| [`reporters/python/surfactor_report.py`](../reporters/python/surfactor_report.py) | anywhere with Python 3.8+ | `check(fn)` for a function, `check_command(argv)` for an external check. Standard library only — nothing to `pip install` on a jump box. |

All three read `SURFACTOR_URL`, `SURFACTOR_NODE`, `SURFACTOR_WRITE_TOKEN` and
`SURFACTOR_REPORTED_BY` from the environment and never echo the token. All three
use the same four exit codes (`0` up, `1` down, `2` degraded, `3` unknown) in
both directions, so a check written for one drops into another.

## Reporters, by the question they answer

The **demo-seed node** column names the node in `scripts/seed-demo.py`, so you
can point an example at a seeded dev instance and watch a lamp move before
pointing it at anything that matters.

### Shipped

| Question | Reporter | Platform | Demo-seed node |
|---|---|---|---|
| Is this TCP port accepting connections? | [`bash/check-tcp-port.sh`](../reporters/bash/check-tcp-port.sh) | Linux / macOS | *TCP 587 accepting* (Email Flow, stop 5) · *IMAP port answers (strict rule)* (Webmail (strict)) |
| Is this TCP port accepting connections? | [`powershell/Check-TcpPort.ps1`](../reporters/powershell/Check-TcpPort.ps1) | Windows | *TCP 587 accepting* (Email Flow, stop 5) |
| Is this TCP port accepting connections? | [`python/check_tcp_port.py`](../reporters/python/check_tcp_port.py) | any | *TCP 587 accepting* (Email Flow, stop 5) · *IMAP port answers (lenient rule)* (Webmail (lenient)) |
| Does RADIUS actually accept an authentication, not just answer on 1812? | [`bash/radius-auth.sh`](../reporters/bash/radius-auth.sh) (radclient, PAP) | Linux | *RADIUS accepts auth* (VPN access, Staff Wi-Fi) |
| Would a laptop get onto the 802.1X network right now — the full PEAP/MSCHAPv2 exchange? | [`bash/radius-8021x.sh`](../reporters/bash/radius-8021x.sh) (eapol_test) | Linux | *RADIUS accepts auth* (Staff Wi-Fi) |
| Is NPS still granting access to real users? (traffic, not a synthetic test — read its header) | [`powershell/Radius-NpsAccepts.ps1`](../reporters/powershell/Radius-NpsAccepts.ps1) | Windows, on the NPS server | *RADIUS accepts auth* |
| Is the KDC issuing Kerberos tickets? | [`bash/kerberos-kinit.sh`](../reporters/bash/kerberos-kinit.sh) (keytab) · [`powershell/Check-AdKerberosTicket.ps1`](../reporters/powershell/Check-AdKerberosTicket.ps1) | Linux · Windows | *Active Directory: Kerberos ticket issued* (Staff sign-in, File shares, HR self-service) |
| Does the directory bind and answer an LDAP query? | [`bash/ldap-bind.sh`](../reporters/bash/ldap-bind.sh) · [`powershell/Check-AdLdapBind.ps1`](../reporters/powershell/Check-AdLdapBind.ps1) | Linux · Windows | *Active Directory: LDAP bind* (Staff Wi-Fi) |
| Is THIS host's domain join / secure channel still good? | [`bash/ad-testjoin.sh`](../reporters/bash/ad-testjoin.sh) · [`powershell/Check-AdSecureChannel.ps1`](../reporters/powershell/Check-AdSecureChannel.ps1) | Linux · Windows | none — per host; name a node for the host |
| Is this DC's copy of the directory current — inbound replication freshness? | [`powershell/Check-AdReplication.ps1`](../reporters/powershell/Check-AdReplication.ps1) | Windows (AD module or repadmin) | none — one node per DC |
| Is this DC actually being a DC — services, advertising, shares (dcdiag)? | [`powershell/Check-AdDcHealth.ps1`](../reporters/powershell/Check-AdDcHealth.ps1) | Windows (dcdiag) | none — one node per DC |
| Is this Windows service running? (and a service name nobody has is grey, not red) | [`powershell/Check-WindowsService.ps1`](../reporters/powershell/Check-WindowsService.ps1) | Windows | *Spooler service running* (Printing, stop 2) |
| Did the scheduled job run, and did it work — result AND how long ago? | [`powershell/Check-ScheduledTask.ps1`](../reporters/powershell/Check-ScheduledTask.ps1) | Windows | *Last job completed* (Backups, stop 3) |
| Is the print queue moving, or merely present? | [`powershell/Check-PrintQueue.ps1`](../reporters/powershell/Check-PrintQueue.ps1) | Windows, on the print server | *Print server answers* (Printing, stop 1) |
| Has this volume got room left — free % and free GB, two thresholds each? | [`powershell/Check-DiskHeadroom.ps1`](../reporters/powershell/Check-DiskHeadroom.ps1) | Windows | *Data volume has headroom* (File shares, stop 6) |
| Can a client actually open this SMB share? | [`powershell/Check-SmbShare.ps1`](../reporters/powershell/Check-SmbShare.ps1) | Windows, from a client | *File server SMB responding* (File shares, stop 5) |
| Has this event-log pattern stopped happening? | [`powershell/Check-EventLogPattern.ps1`](../reporters/powershell/Check-EventLogPattern.ps1) | Windows | none — name a node for the pattern |
| Will submission accept a real login — a genuine AUTH exchange, not a banner? | [`bash/smtp-auth.sh`](../reporters/bash/smtp-auth.sh) (swaks) · [`powershell/Check-SmtpAuth.ps1`](../reporters/powershell/Check-SmtpAuth.ps1) | Linux · Windows | *SMTP AUTH accepted* (Email Flow) |
| Can a mail client log in and open its inbox? | [`python/imap_login.py`](../reporters/python/imap_login.py) | any | *Roundcube → Dovecot IMAP auth* (Webmail UI) |
| Is this page serving the right thing, not just answering 200? | [`bash/http-content.sh`](../reporters/bash/http-content.sh) (curl) · [`powershell/Check-HttpContent.ps1`](../reporters/powershell/Check-HttpContent.ps1) | Linux · Windows | *nginx serving*, *Roundcube responds* (Webmail UI) |
| Does a message someone sends actually ARRIVE? | [`python/mail_canary.py`](../reporters/python/mail_canary.py) | any | none — give the end-to-end claim its own node |
| Does THIS resolver answer THIS question, with the answer I expect? | [`bash/dns-answer.sh`](../reporters/bash/dns-answer.sh) · [`powershell/Check-DnsAnswer.ps1`](../reporters/powershell/Check-DnsAnswer.ps1) | Linux · Windows | *Internal DNS answers*, *External DNS resolution* |
| Can this host reach its next hop at all? | [`bash/gateway-reachable.sh`](../reporters/bash/gateway-reachable.sh) · [`powershell/Check-GatewayReachable.ps1`](../reporters/powershell/Check-GatewayReachable.ps1) | Linux · Windows | *Core router reachable* |
| Would a machine plugged in right now get an address? | [`bash/dhcp-lease.sh`](../reporters/bash/dhcp-lease.sh) (dhcping / nmap, from the wire) | Linux | *DHCP lease issued* |
| Is the DHCP scope going to run out of addresses? | [`powershell/Check-DhcpScope.ps1`](../reporters/powershell/Check-DhcpScope.ps1) (on the server; free leases → degraded) | Windows | *DHCP lease issued* |
| Does TLS complete, and does the chain verify? | [`bash/tls-handshake.sh`](../reporters/bash/tls-handshake.sh) · [`powershell/Check-TlsHandshake.ps1`](../reporters/powershell/Check-TlsHandshake.ps1) | Linux · Windows | *TLS handshake completes* |
| How long until this certificate takes the service down? | [`bash/tls-expiry.sh`](../reporters/bash/tls-expiry.sh) · [`powershell/Check-TlsExpiry.ps1`](../reporters/powershell/Check-TlsExpiry.ps1) | Linux · Windows | none — give it its own node beside the handshake |
| Will the firewall let this host out on this port? | [`bash/egress-port.sh`](../reporters/bash/egress-port.sh) · [`powershell/Check-EgressPort.ps1`](../reporters/powershell/Check-EgressPort.ps1) | Linux · Windows | *Egress firewall permits 25/tcp*, *…443 to acquirer* |
| Did the job that writes this file actually run? (backup / dump / export canary) | [`bash/file-fresh.sh`](../reporters/bash/file-fresh.sh) | Linux / macOS | *Last job completed*, *Offsite sync current* |

The three port checks answer the same question on purpose: it is the "hello
world" here, solved once per language so you can compare the shape. The
authentication reporters are the opposite: each header spends most of its
length on what the check **cannot** conclude, because for RADIUS and Kerberos
silence and refusal look different and only one may turn a lamp red.

The six Windows-only reporters are where `unknown` does most of the work. On
Windows the check usually does run and still tells you nothing: the service
name has a typo, the task has never run, the share said "access denied" about
your task account, `Get-WinEvent` threw because nothing matched. Each has an
obvious implementation that turns into a red lamp.
[`reporters/powershell/README.md`](../reporters/powershell/README.md) tables
every path to grey next to the `down` it would otherwise have been, with the
one-line smoke test for each script.

**The mail reporters draw a boundary the port checks don't.** `smtp-auth.sh`,
`Check-SmtpAuth.ps1` and `imap_login.py` report `unknown`, not `down`, when the
connection never produced a banner, where `check-tcp-port.sh` reports `down` for
the same refusal. They are two nodes asking two questions: "TCP 587 accepting"
is about the port, so a refusal is its answer; "SMTP AUTH accepted" is about
the authentication stack, which a connection with no greeting never exercised.
On the same server, a dead mail host reads **TCP red, AUTH grey**: one outage,
two honest answers, and the red one names the stop that failed. Keep them on
separate nodes; one node fed by both would flap.

**The canary is the only reporter that can say mail is not being delivered.**
The others prove a component answered, and can all be green while nothing moves
(a queue that never drains, a transport map pointing at a vanished host, a
mailbox nobody delivers into). It sends a message with a token and watches an
IMAP mailbox for it. If *submission* fails, nothing entered the mail system and
the canary has observed nothing about delivery, so it goes grey and
`smtp-auth.sh` on its own node goes red. Its header argues this at length,
because "mail did not arrive, so mail is broken" is a tempting wrong edit.

The plumbing reporters are where one outage must give **two different honest
answers**, and `dns-answer.sh` says so explicitly. Its `DNS_SUBJECT` decides
what a silent resolver means: on *Internal DNS answers* the resolver is the
**subject**, so its silence is that node's failure (`down`); on a node about a
zone reached *through* it, the resolver is only the **road**, so silence means
we could not ask (`unknown`). The lab runs the same file both ways, and
`break dns` turns one row red and the other grey in the same second. Get it
backwards and a healthy Active Directory zone goes red because a forwarder
died, and the path breaks at the wrong stop.

Two more headers are worth reading before deploying, because each names the
one way it can lie: `gateway-reachable.sh` calls an ICMP-suppressing router
`down` forever unless you set `GATEWAY_PORT`, and `egress-port.sh` can't tell a
firewall DROP from a target that is switched off, so the target must be
something always listening.

**All seventeen lab rows run shipped files** against real daemons in
[`reporters/lab`](../reporters/lab/README.md): both RADIUS reporters,
`kerberos-kinit.sh`, `ldap-bind.sh`, the bash and Python port checks (bash three
times, Python twice, including both on the same IMAP port for the
[Managing expectations](#managing-expectations) demonstration below),
`dns-answer.sh` (twice, once per `DNS_SUBJECT`), `dhcp-lease.sh`,
`tls-handshake.sh`, `tls-expiry.sh`, `smtp-auth.sh`, `imap_login.py`,
`http-content.sh` and `mail_canary.py`. `egress-port.sh` is the one shipped
Linux reporter without a lab row: the lab deliberately reaches nothing outside
its bridge network, which is exactly what an egress check must do, so it is
exercised from a real host instead (see [the worked
deployment](#running-them-for-real--the-worked-deployment)). The PowerShell
half has no lab counterpart and is proved by reading.

### Planned — milestone M10

Empty: every planned row (TASK-93 to TASK-99) has shipped. When the next
milestone plans reporters, add one row per backlog task here, each naming the
demo-seed node whose lamp is waiting for it.

## Managing expectations

Stop a service and the path sometimes goes **red**, sometimes just **grey**.
Both are correct: which you get is a rule your reporter declares, not a
judgement surfactor makes. Tell operators that before they wire up their first
probe, not after.

### One outage, two boards

Two seeded paths exist to show this. They are identical (same two stops, same
order, and the second stop is the same shared component) except for which
shipped port reporter feeds the first:

| Path | Its IMAP port stop | Fed by | The rule that reporter declares |
|---|---|---|---|
| **Webmail (strict)** | IMAP port answers (strict rule) | [`bash/check-tcp-port.sh`](../reporters/bash/check-tcp-port.sh) | a connection that failed is an answer → **`down`** |
| **Webmail (lenient)** | IMAP port answers (lenient rule) | [`python/check_tcp_port.py`](../reporters/python/check_tcp_port.py) | *no route to host* describes this box's network, not the target's, so we never asked → **`unknown`** |

Now stop Dovecot:

![Two identical webmail paths. With Dovecot running both read up. With Dovecot stopped, the path fed by the bash port reporter turns red and the path fed by the Python one turns grey — the same outage, the same second, two different colours, chosen by the reporters.](img/managing-expectations.svg)

One daemon died: one path is red, its twin grey, and surfactor treats both rows
identically.

### Surfactor will not pick for you

The right rule depends on **where the reporter runs**, and only you know that
([details below](#choosing-what-no-route-to-host-means--down-or-unknown)).
Imposing either would mean surfactor inventing verdicts, and the first invented
red makes the board not worth looking at. It relays what a reporter asserted
and never supplies the assertion.

Grey is the safe default, and its price is that **a dead service can sit grey.**
That is the accepted false negative behind [the one rule](#the-one-rule-in-one-line).

### Getting the red you want

1. **Pick the rule.** Copy the reporter whose rule you want, or flip one branch
   (see [Choosing what "no route to host" means](#choosing-what-no-route-to-host-means--down-or-unknown)).
   Either is a two-line edit.
2. **Record which you picked in the node's description.** The two rules put the
   same outage on opposite sides of the board; later, the description is the
   only record of your choice.
3. **Make silence the failure, per node, in advance**, with `expect_every` plus
   `"on_timeout": "down"`, the dead man's switch
   ([CONTRACT.md](../reporters/CONTRACT.md#pair-every-reporter-with-expect_every)).
   A reporter that stops then turns the lamp red on a deadline you set: the one
   red lamp with no report behind it, red because you declared it would be.

There is no global "silence means down"; that would be surfactor supplying the
judgement ([spec §0](../spec.md)).

### The other half: a grey stop does not grey the path

The rollup is *any stop down → down; else any degraded → degraded; **else any
up → up**; else unknown.* So nine green stops and one grey one read **up**: the
grey stop shows on the rail and in the `unknown` count, but an unknown stop
asserts nothing, so it can't outvote one that was checked. That is why the demo
pair is only two stops long: one healthy stop in the lenient chain would keep
it green and hide the point.

### Running the demonstration

`scripts/seed-demo.py` seeds the pair (additively, and `--sync` respects it),
and [`reporters/lab`](../reporters/lab/README.md) paints it from real daemons:
both port reporters run against the lab's Dovecot on 143, so
`./lab.sh break dovecot` turns the strict path red and the lenient path grey on
the same board in the same second. The lab README's *Pointing the lab at a dev
board* has the two `LAB_NODE_*` ids and the exact command; observed states are
in `reporters/lab/runs/`.

This pair is also the centrepiece of the public sandbox (TASK-124): the one
thing a buyer should be able to break and watch disagree.

> Vault: `APPDEV/Surfactor/Gotchas/` holds the internal working-out. This
> section is the user-facing half of the same family as
> `orphan-nodes-are-never-timed-out-but-the-panel-says-they-will-be` and
> `relative-source-paths-break-when-the-installer-copies-a-reporter`, both cases
> where a silence was read as a verdict.

## Choosing what "no route to host" means — down, or unknown?

The two port checks disagree about one case **on purpose**, so you can pick the
rule your environment wants:

| | `bash/check-tcp-port.sh` | `python/check_tcp_port.py` |
|---|---|---|
| port refused or reset | down | down |
| connect timed out | down | down |
| name does not resolve | unknown | unknown |
| **no route to host / network unreachable** | **down** | **unknown** |

The bash file's reasoning: the name resolved, so we knew who to ask, and the
connection never completed; that is a check that ran. The Python file's: a
kernel saying *no route* describes **this** host's network, not the target's,
so the probe never got to ask, and only an asked question may turn a lamp red.
Both are defensible. A reporter on the same LAN as its target should probably
say down (a missing route there is the outage); one behind a flaky VPN should
say unknown, or every VPN blip paints the estate red. As James put it
(2026-09-07): *"This is a choice of the operator to make what they want in their
environment. Having both examples is useful."*

**To switch the rule**, copy the file whose rule you want, or flip one branch:
in the Python reporter the final `except OSError` returns `UNKNOWN`, so return
`DOWN` there; in the bash reporter add an `EHOSTUNREACH` check on the connect
result before `return 1`. Note your choice in the node's description. The lab's
`break dovecot` and the seeded `Webmail (strict)` / `Webmail (lenient)` pair
from [Managing expectations](#managing-expectations) show the difference.

## Downloading them

The machine that runs a reporter rarely wants a git client, so every release
carries **`surfactor-reporters-<version>.zip`** alongside the binaries, built by
`make release` and attached to the GitHub Release by a tag push:

```bash
unzip surfactor-reporters-v0.7.0.zip && cd surfactor-reporters-v0.7.0
cat VERSION                      # v0.7.0 — git describe of the commit it came from
```

Inside: `reporters/{bash,powershell,python,wrappers}`, `reporters/CONTRACT.md`,
this page as `docs/reporters.md`, the `VERSION` stamp and a short README. The
repository layout is kept, so links between the contract and this index still
resolve; links to `spec.md` and the top-level `README.md` don't, and point back
at the repository.

**`reporters/lab/` is not in the archive.** It is Docker dev tooling whose
passwords are committed on purpose, as its README explains. Shipped alone, it
would put a domain Administrator password and a RADIUS shared secret on a jump
box with nothing to say they guard nothing. Clone the repository for the lab.

`VERSION` reading `dev` means the archive was packaged outside `make release`,
and the scripts in it are whatever was in the working tree at the time.

## Running them on a schedule

A reporter runs for half a second and exits; something has to run it every
minute, hand it its environment and keep the token off the command line.
[`reporters/wrappers`](../reporters/wrappers) wraps the same reporter five ways
(systemd timer, Windows Scheduled Task, Kubernetes CronJob, Docker one-shot,
GitHub Actions deploy window), each with its `expect_every` and each getting the
same four things right: the token comes from a file with restricted mode, a hung
run doesn't stack up behind itself, the check's exit code reaches the scheduler,
and an unreachable board never fails the host's job.

## Proving a reporter

A reporter you have only read is a guess. The branch between `down` and
`unknown`, which the rule above is all about, never runs on a healthy network,
so the case that matters is the one you've never seen.

**[`reporters/lab`](../reporters/lab/README.md)** shows it: real Samba Active
Directory, FreeRADIUS, dnsmasq, Postfix, Dovecot and nginx in containers. Bring
them up, run every check, break something on purpose, and compare the two
tables.

```bash
make lab-up && make lab-seed
make lab-check LABEL=baseline
make lab-break WHAT=all
make lab-check LABEL=broken
make lab-restore && make lab-down
```

It has caught real bugs in shipped reporters: the bash TCP check reporting
**`down` for a healthy service behind a broken resolver**, `radius-8021x.sh`
reporting **`down` for a RADIUS server that never replied**, `eapol_test`
aborting on a host name, and five reporters committed without their executable
bit. None threw an exception or failed a test. `reporters/lab/README.md`
§"What the lab has already caught" has all seven, and `reporters/lab/runs/`
holds the tables.

## Running them for real — the worked deployment

Six of these run on jdebian on **user** systemd timers, feeding the dev board at
`http://localhost:8434`: `dns-answer.sh` against the resolver that
serves the `.tlocal` names, `gateway-reachable.sh` against this box's actual
default gateway, `tls-handshake.sh` against traefik's real tailnet certificate,
`egress-port.sh` out on 25/tcp, `file-fresh.sh` as a backup-freshness canary,
and one deliberate flapper for demonstrations.

- The pattern, and the four decisions worth copying:
  [`reporters/wrappers/systemd/README.md`](../reporters/wrappers/systemd/README.md).
- Which node each timer feeds, and how to stop them: the vault note
  `APPDEV/Surfactor/Working notes/Dev reporters on jdebian 2026-09-07.md`.

Have one such deployment somewhere you can break on purpose. The lab proves the
reporters against services you can stop; the timers prove the other half, that
a schedule, an `expect_every`, a token file and a node id all line up, which
nothing in this repository can test for you.

## Writing your own

1. **Pick the question first.** A node is a stop on someone's route, so its name
   is a checkable claim: *SMTP AUTH accepted*, not *mail server*. If no check
   can settle it, it isn't a node.
2. **Write the check so it can decline.** Three outcomes, not two: passed,
   failed and *could not tell*. The third keeps the board honest.
3. **Wrap it in the reporter for your platform.** That is the whole reporter.
4. **Set `expect_every` to your interval plus slack** (two or three intervals),
   so surfactor notices when the reporter stops rather than showing you a green
   lamp lit by a dead cron job.
5. **Give it its own node.** Two reporters on one node fight, and the board flaps
   until someone reads the ⇄.

The long form of all five is [`reporters/CONTRACT.md`](../reporters/CONTRACT.md); the
API around them is in the [README](../README.md#api-reference).
