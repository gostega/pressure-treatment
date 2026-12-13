<#
.SYNOPSIS
    "Is this Windows service running?" — the service watchdog, read from the
    box that owns the service.

.DESCRIPTION
    The cheapest check on Windows and the one most often written wrongly. A
    service has seven states, not two, and three of them are neither "serving"
    nor "failed":

        Running                            up
        StartPending, ContinuePending      degraded — on its way up, not there yet
        StopPending, PausePending          degraded — still answering, on its way out
        Stopped, Paused                    down — we asked the SCM and it is not serving
        no such service                    unknown — see below
        the SCM would not answer           unknown

    Give it several names and the worst answer wins, with one deliberate
    difference from surfactor's own path rollup: here **unknown beats up**. A
    path with an unknown stop and an up stop is up because the up stop really is
    up; a node claiming "these three services are running" when one of them
    could not be looked at is a claim we cannot make. Partial ignorance about a
    single claim is ignorance.

        Demo-seed node: "Spooler service running" (Printing, stop 2)
        Schedule:       every 60 s          expect_every: 180

    WHAT IT CANNOT CONCLUDE:

    * **That the service works.** Running is a statement about a process, not
      about what it does. The spooler is Running on every print server that has
      stopped printing — that is what Check-PrintQueue.ps1 is for, and why the
      seeded Printing path carries both lamps.
    * **Anything, when the name is wrong.** A service that does not exist on
      this box reports `unknown`, never `down`. "SPOOLER" typed as "Spoler", a
      role that was never installed, a service that only exists on the other
      SKU, a name that differs between Windows versions — none of those is an
      outage of the thing you meant to watch, and a red lamp caused by a typo in
      a scheduled task is exactly the failure that costs the board its
      credibility (spec §0). The lamp goes grey and the note says the name was
      not found, which is a five-second diagnosis.
    * **Anything about another machine.** There is no -ComputerName here on
      purpose: `Get-Service -ComputerName` needs Windows PowerShell 5.1 (PS7
      dropped it) and RPC across the network, so a firewall rule and a stopped
      service produce the same answer. Run it on the box, as a scheduled task
      under SYSTEM, and the ambiguity is gone — the host either runs the check
      or it is silent, and silence is what `expect_every` is for.

.EXAMPLE
    $env:SURFACTOR_URL = 'http://surfactor.internal:9090'
    $env:SURFACTOR_NODE = '21'
    .\Check-WindowsService.ps1 -Name Spooler

.EXAMPLE
    Register it, reading the token from the task account's environment and never
    from the command line:

    schtasks /Create /SC MINUTE /MO 1 /RU SYSTEM /TN "surfactor spooler" /TR `
      "powershell -NoProfile -ExecutionPolicy Bypass -File C:\ops\surfactor\Check-WindowsService.ps1 -Name Spooler"

.NOTES
    Environment (parameters default to these, so the scheduled task carries no
    arguments — see ../CONTRACT.md §Secrets):

        SERVICE_NAME   service name(s), comma-separated   no default (required)

    The name wanted is the SERVICE name (`Spooler`, `W32Time`, `MSSQLSERVER`),
    not the display name. `Get-Service | Format-Table Name, DisplayName` on the
    box settles it, and getting it wrong shows up as a grey lamp saying so.
#>

[CmdletBinding()]
param(
    [string[]]$Name = $(if ($env:SERVICE_NAME) { $env:SERVICE_NAME -split ',' | ForEach-Object { $_.Trim() } } else { @() })
)

. "$PSScriptRoot\Report-Surfactor.ps1"

# The worst answer wins, and unknown outranks up — see the header.
$script:Rank = @{ 'down' = 3; 'degraded' = 2; 'unknown' = 1; 'up' = 0 }

exit (Invoke-SurfactorCheck {
    if (-not $Name -or $Name.Count -eq 0) {
        Write-Warning 'service: no service name given (-Name, or $env:SERVICE_NAME)'
        return 'unknown'
    }

    $worst = 'up'
    foreach ($n in $Name) {
        $state = 'unknown'
        try {
            # -ErrorAction Stop matters: without it Get-Service writes an error
            # and returns $null, and $null read as $false would be a red lamp
            # for a service name nobody typed correctly.
            $svc = Get-Service -Name $n -ErrorAction Stop
            switch ([string]$svc.Status) {
                'Running'        { $state = 'up';       Write-Host "service: $n is Running" }
                'StartPending'   { $state = 'degraded'; Write-Warning "service: $n is StartPending — coming up, not serving yet" }
                'ContinuePending'{ $state = 'degraded'; Write-Warning "service: $n is ContinuePending — resuming, not serving yet" }
                'StopPending'    { $state = 'degraded'; Write-Warning "service: $n is StopPending — still answering, on its way out" }
                'PausePending'   { $state = 'degraded'; Write-Warning "service: $n is PausePending — still answering, on its way out" }
                'Stopped'        { $state = 'down';     Write-Warning "service: $n is STOPPED" }
                'Paused'         { $state = 'down';     Write-Warning "service: $n is PAUSED — it is not serving" }
                default          { $state = 'unknown';  Write-Warning "service: $n reported an unreadable status '$($svc.Status)'" }
            }
        } catch {
            # NoServiceFoundForGivenName is "cannot find any service with
            # service name X". Matched on the error id, never on the message:
            # the message is localised, and a German Windows would fall through
            # to the generic branch. Same grey lamp either way — but the note is
            # the part somebody reads at 08:00.
            if ($_.FullyQualifiedErrorId -like 'NoServiceFoundForGivenName*') {
                Write-Warning "service: '$n' does not exist on $env:COMPUTERNAME — a typo, or a role that was never installed, is not an outage"
            } else {
                Write-Warning "service: could not query '$n' ($($_.Exception.Message))"
            }
            $state = 'unknown'
        }
        if ($script:Rank[$state] -gt $script:Rank[$worst]) { $worst = $state }
    }

    return $worst
})
