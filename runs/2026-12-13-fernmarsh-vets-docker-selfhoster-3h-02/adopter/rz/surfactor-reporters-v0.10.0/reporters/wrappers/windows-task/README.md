# Windows Scheduled Task

```
Register-SurfactorReporter.ps1   registers one reporter, environment and all
SurfactorReporter.xml            the same task as importable XML, for GPO / MDM estates
```

Task Scheduler has **no environment section** — a task is a command line and a
principal, and that is all. So the environment goes in a small launcher `.cmd`
with an ACL on it, and the task runs that one file. It is the closest Windows
has to systemd's `EnvironmentFile=`, and it is there for the reason
[`../../CONTRACT.md`](../../CONTRACT.md) §Secrets gives: a token on the command
line is in `%WINDIR%\System32\Tasks\<task>` as world-readable XML, in the
process command line in Task Manager, in 4688 audit events, and therefore in
the SIEM.

## The one call

```powershell
.\Register-SurfactorReporter.ps1 -TaskName 'surfactor mail01 587' `
    -Reporter C:\ops\surfactor\Check-TcpPort.ps1 -Node 17 -EveryMinutes 1 `
    -Arguments '-TargetHost mail01 -Port 587' `
    -Url http://surfactor.internal:9090 -Force
```

That is the worked example this directory is written around — the Windows TCP
port check against mail01:587. **TASK-95's DNS reporter is not on this branch
yet**; when it lands, swap the `-Reporter` path and nothing else changes.

A reporter whose parameters come from the environment (most of them do — see
each file's `.NOTES`) needs no `-Arguments` at all:

```powershell
.\Register-SurfactorReporter.ps1 -TaskName 'surfactor spooler' `
    -Reporter C:\ops\surfactor\Check-WindowsService.ps1 -Node 21 -EveryMinutes 1 `
    -CheckEnvironment @{ SERVICE_NAME = 'Spooler' } -Force
```

It writes `C:\ProgramData\surfactor\surfactor-spooler.cmd`, ACLs it to SYSTEM
and Administrators with inheritance off, registers the task under SYSTEM, and
prints the `expect_every` to set on the node.

Prove it before you walk away:

```powershell
Start-ScheduledTask -TaskName 'surfactor spooler'
(Get-ScheduledTaskInfo -TaskName 'surfactor spooler').LastTaskResult   # 0 up · 1 down · 2 degraded · 3 unknown
```

Last Run Result is the check's own exit code, on purpose: the scheduler's own
column tells you what the board is being told.

## Where the token should live

In order of preference:

1. **A machine environment variable**, set once, inherited by every task running
   as SYSTEM. Nothing per-task to protect.
   ```powershell
   [Environment]::SetEnvironmentVariable('SURFACTOR_WRITE_TOKEN', '<token>', 'Machine')
   ```
2. **The launcher**, via `-WriteToken`, if you would rather it were in one
   ACL'd file than in the machine environment.
3. Never on the command line, never in the task XML, never in `-Arguments`.

`-Arguments` is passed to the reporter and therefore appears in argv and in the
launcher. Anything sensitive belongs in `-CheckEnvironment` instead.

## Accounts

`SYSTEM` is the default and is right for almost everything here: the domain
trust check *is* the machine account, the event-log reporters need the Security
log, and no password is stored anywhere.

Two cases where it is wrong:

* **SMB.** Under SYSTEM the share is opened as the *machine* account
  (`DOMAIN\HOST$`). Grant the computer object read on the canary, or run that
  one task as a gMSA — `-RunAs 'CORP\svc-surf$'`, which registers with no
  password to store.
* **A network resource that will not accept the machine account.** Same answer:
  a gMSA. This script will not set up a task with a stored user password, which
  is the thing it exists to avoid.

## expect_every

**Interval × 3**, plus however long the check can legitimately take
([`../../CONTRACT.md`](../../CONTRACT.md)). The register script prints the number
and the call; here it is by hand:

| `-EveryMinutes` | `expect_every` |
|---|---|
| 1 | 180 |
| 2 | 420 |
| 5 | 900 |
| 15 | 2700 |
| nightly | 93600 (26 h) |

```powershell
Invoke-RestMethod -Method Patch -Uri "$env:SURFACTOR_URL/api/nodes/17" `
  -ContentType application/json -Body '{"expect_every": 180}'
```

## The XML, for estates that deploy tasks as XML

`SurfactorReporter.xml` is the same task, with the launcher path and the
description as the two things to edit. Import it with the API rather than
`schtasks`, which is fussy about the file's encoding:

```powershell
Register-ScheduledTask -TaskName 'surfactor mail01 587' `
    -Xml (Get-Content -Raw .\SurfactorReporter.xml)
```

```cmd
:: schtasks wants UTF-16; if it says the XML is malformed, that is why
schtasks /Create /TN "surfactor mail01 587" /XML SurfactorReporter.xml /RU SYSTEM
```

The four settings in it that are not the defaults, and why:

| Setting | Value | Why |
|---|---|---|
| `MultipleInstancesPolicy` | `IgnoreNew` | a hung check must not stack up behind itself. The killed run reports nothing, the node goes stale, and stale is grey — right for a check that never reached a verdict |
| `RunOnlyIfNetworkAvailable` | `false` | the "network available" test is not the network your check needs, and a skipped run is a silent one. Let the check run and report `unknown` itself |
| `DisallowStartIfOnBatteries` / `StopIfGoingOnBatteries` | `false` | a laptop on battery is exactly when you want to know |
| `ExecutionTimeLimit` | `PT5M` | the backstop for a check hung inside Windows — the reporters have no timeout of their own for SMB or RPC calls |

The `BootTrigger` with a one-minute delay is there so a rebooted box starts
reporting without waiting for the next repetition window.
