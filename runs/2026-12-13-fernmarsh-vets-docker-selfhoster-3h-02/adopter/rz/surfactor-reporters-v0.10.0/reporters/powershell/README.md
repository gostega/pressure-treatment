# PowerShell reporters

Everything here is one file plus [`Report-Surfactor.ps1`](Report-Surfactor.ps1),
the shared reporter it dot-sources. No modules to install, no build step,
Windows PowerShell 5.1 and PowerShell 7+ both work — the boxes that most need a
reporter are the ones nobody wants to install anything on.

The rules they all honour are in [`../CONTRACT.md`](../CONTRACT.md); the index by
the question each answers is [`../../docs/reporters.md`](../../docs/reporters.md).
The one that matters, everywhere below: **a check that could not run reports
`unknown`, never `down`.**

## What is here

| Reporter | The question | Demo-seed node | Schedule → `expect_every` |
|---|---|---|---|
| [`Check-WindowsService.ps1`](Check-WindowsService.ps1) | is this service running? | *Spooler service running* | 60 s → 180 |
| [`Check-ScheduledTask.ps1`](Check-ScheduledTask.ps1) | did the job run, and did it work? | *Last job completed* | 15 min → 2700 |
| [`Check-PrintQueue.ps1`](Check-PrintQueue.ps1) | is the print queue moving? | *Print server answers* | 2 min → 420 |
| [`Check-DiskHeadroom.ps1`](Check-DiskHeadroom.ps1) | has this volume got room left? | *Data volume has headroom* | 5 min → 900 |
| [`Check-SmbShare.ps1`](Check-SmbShare.ps1) | can a client use this share? | *File server SMB responding* | 2 min → 420 |
| [`Check-EventLogPattern.ps1`](Check-EventLogPattern.ps1) | has this stopped happening? | none — name a node for the pattern | 5 min → 900 |
| [`Check-TcpPort.ps1`](Check-TcpPort.ps1) | is this port accepting? | *TCP 587 accepting* | 60 s → 180 |
| [`Check-AdSecureChannel.ps1`](Check-AdSecureChannel.ps1) | is this host's domain trust intact? | none — per host | hourly → 7200 |
| [`Check-AdKerberosTicket.ps1`](Check-AdKerberosTicket.ps1) | is the KDC issuing tickets? | *Active Directory: Kerberos ticket issued* | 5 min → 900 |
| [`Check-AdLdapBind.ps1`](Check-AdLdapBind.ps1) | does the directory bind and answer? | *Active Directory: LDAP bind* | 5 min → 900 |
| [`Check-AdReplication.ps1`](Check-AdReplication.ps1) | is this DC's copy current? | none — one node per DC | 15 min → 2700 |
| [`Check-AdDcHealth.ps1`](Check-AdDcHealth.ps1) | is this DC being a DC? | none — one node per DC | 15 min → 2700 |
| [`Radius-NpsAccepts.ps1`](Radius-NpsAccepts.ps1) | is NPS still granting access? | *RADIUS accepts auth* | 5 min → 900 |

`expect_every` is your interval plus slack — two or three intervals, so a slow
run does not grey the lamp and a dead reporter does not stay green
([`../CONTRACT.md`](../CONTRACT.md) §Pair every reporter with `expect_every`).

## Running the set on a Windows box

**1. Get the files there.** Copy the whole folder — every reporter dot-sources
`Report-Surfactor.ps1` from `$PSScriptRoot`, so they have to stay together:

```powershell
New-Item -ItemType Directory -Force C:\ops\surfactor | Out-Null
Copy-Item \\build01\share\reporters\powershell\*.ps1 C:\ops\surfactor\
```

**2. Unblock them if they arrived in a zip or over the web.** A downloaded file
carries a `Zone.Identifier` stream and PowerShell refuses to run it with a
message about the execution policy, which reads as an execution-policy problem
and is not one:

```powershell
Get-ChildItem C:\ops\surfactor\*.ps1 | Unblock-File
```

**3. Set the environment, not the command line.** The node id, the URL and above
all the write token belong in the environment of the account the task runs as —
a token in a `/TR` argument is in the Task Scheduler XML, in the event log, and
in anything that echoes a command line ([`../CONTRACT.md`](../CONTRACT.md)
§Secrets). Machine-wide, for tasks running as SYSTEM:

```powershell
[Environment]::SetEnvironmentVariable('SURFACTOR_URL', 'http://surfactor.internal:9090', 'Machine')
[Environment]::SetEnvironmentVariable('SURFACTOR_WRITE_TOKEN', '<token>', 'Machine')
```

`SURFACTOR_NODE` is per reporter, so it goes on the task itself — see
[`../wrappers/windows-task/`](../wrappers/windows-task/), which registers a task
with its environment set at task level and no arguments on the command line.

**4. Smoke-test each one before you register anything** (next section), then
register them: `Register-SurfactorReporter.ps1` in
[`../wrappers/windows-task/`](../wrappers/windows-task/) does it in one call.

**5. Set `expect_every` on each node** from the table above, so surfactor
notices when a reporter stops rather than showing you a green lamp lit by a
scheduled task that has been failing to start since the last reboot.

## Smoke tests

Each line runs the check **without a surfactor to report to**: the URL points at
the discard port, so delivery fails fast, the reporter warns and carries on
(never fail your own job because the board is unreachable), and you still get
the verdict on stdout and the exit code in `$LASTEXITCODE` —
**0 up · 1 down · 2 degraded · 3 unknown**. Nothing on a board can move, so
these are safe to run anywhere.

```powershell
cd C:\ops\surfactor
$env:SURFACTOR_URL = 'http://127.0.0.1:9'; $env:SURFACTOR_NODE = '1'

# service watchdog — 0 on any box where the spooler runs
.\Check-WindowsService.ps1 -Name Spooler;                       $LASTEXITCODE

# scheduled task result — expect 3 (no such task) until you point it at a real one
.\Check-ScheduledTask.ps1 -TaskName 'Nightly backup' -TaskPath '\Backups\'; $LASTEXITCODE

# print queue — 0 on an idle print server, 1 if the spooler is stopped
.\Check-PrintQueue.ps1;                                          $LASTEXITCODE

# disk headroom — 0 on a healthy C:, 2 or 1 as it fills
.\Check-DiskHeadroom.ps1 -DriveLetter C;                         $LASTEXITCODE

# SMB canary — 0 when the share lists; run it from a CLIENT, not the file server
.\Check-SmbShare.ps1 -Path \\fs01\data;                          $LASTEXITCODE

# event-log pattern absent — 0 on a box with no recent disk errors
.\Check-EventLogPattern.ps1 -LogName System -Id 7,11,153 -WindowMinutes 60; $LASTEXITCODE
```

And two deliberate failures worth running once each, because the branch between
`down` and `unknown` is the branch that never executes on a healthy machine:

```powershell
# a name nobody has: MUST print 3, not 1. A typo is not an outage.
.\Check-WindowsService.ps1 -Name Spoler;                         $LASTEXITCODE

# a share nobody has: 3 if the name does not resolve, 1 if the server said no.
.\Check-SmbShare.ps1 -Path \\no-such-host-9f3a\data;             $LASTEXITCODE
```

Then point one at a seeded dev instance and watch the lamp move:

```powershell
$env:SURFACTOR_URL = 'http://surfactor-dev:9090'   # scripts/seed-demo.py has run
$env:SURFACTOR_NODE = '<the id the Nodes page shows>'
.\Check-WindowsService.ps1 -Name Spooler
```

## Every way each of these declines to answer

`unknown` is the whole safety mechanism, so here is every path to it. Read it as
the audit it is: a `$false` reaching the reporter as `down` is the failure mode
these files are written to avoid, and each one below is a place where the
obvious code would have produced exactly that.

| Reporter | Reports `unknown` when | The `down` it would have been |
|---|---|---|
| `Check-WindowsService` | no such service (`NoServiceFoundForGivenName`, matched on the error id, not the localised message); the SCM would not answer; no name given | `Get-Service` without `-ErrorAction Stop` returns `$null`, and `$null` is `$false` is `down` |
| `Check-ScheduledTask` | no such task or path; the ScheduledTasks module is absent; result 0x41301 running, 0x41302 disabled, 0x41303 never run, 0x41325 queued; a result with no run time | "never run" read as "failed"; a task mid-run read as a failed run |
| `Check-PrintQueue` | the Spooler service cannot be read; PrintManagement absent; printers will not enumerate; a queue that will not open | an RPC failure to a print server read as a jammed queue |
| `Check-DiskHeadroom` | no such volume; neither `Get-Volume` nor CIM would answer; a drive letter that is not one | a missing volume read as zero free space — the loudest possible false positive |
| `Check-SmbShare` | the server name does not resolve; **access denied** (the server answered about *us*, not about itself); the path is not UNC | our own expired credential read as a dead file server |
| `Check-EventLogPattern` | the log cannot be read (denied, missing, RPC); `Get-WinEvent` absent; no provider and no id given | worse than a false `down`: `Get-WinEvent` *raises* when nothing matches, so the obvious code greys a healthy box for ever and hides the green case entirely |

The three states below `unknown` are unchanged from the rest of the catalogue:
`down` is only ever a check that ran and failed, `degraded` is only ever
asserted here and never derived by surfactor (ADR 0009), and `up` is a check
that ran and passed.

## Writing another one

```powershell
. "$PSScriptRoot\Report-Surfactor.ps1"

exit (Invoke-SurfactorCheck {
    if (-not (Get-Command Some-Cmdlet -ErrorAction SilentlyContinue)) { return 'unknown' }
    try   { if (Some-Cmdlet -ErrorAction Stop) { return 'up' } else { return 'down' } }
    catch { return 'unknown' }
})
```

Three things the existing files do that are easy to miss:

1. **`-ErrorAction Stop` on the cmdlet that does the checking.** Without it a
   failure returns `$null`, `ConvertTo-SurfactorState` reads `$null` as
   `unknown` but `$false` as `down`, and the difference between them is one
   cmdlet's error behaviour.
2. **Nothing bare in the script block.** `Invoke-SurfactorCheck` takes
   `Select-Object -Last 1` of whatever the block emits, so a stray
   `$svc.Status` on its own line becomes the reporter's verdict. Assign to a
   variable, or pipe to `Out-Null`; use `Write-Host` and `Write-Warning` for
   anything a human reads.
3. **A header saying what the check cannot conclude.** Every file here spends
   most of its length on that, and it is the part that stops the node being
   pointed at a claim it does not settle.
