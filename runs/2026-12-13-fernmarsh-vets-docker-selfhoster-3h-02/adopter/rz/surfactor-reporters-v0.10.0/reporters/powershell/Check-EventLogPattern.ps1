<#
.SYNOPSIS
    "Has this stopped happening?" — an event-log pattern that should be absent,
    checked over a recent window.

.DESCRIPTION
    The inverse of every other reporter here: this one goes green when it finds
    nothing. Give it a log, a provider and/or an event id, and a window:

        no matching events in the window        up
        matches, at or above -MinCount          -PresentState (default degraded)
        the log cannot be read (denied, log
          missing, RPC failed, the module
          absent)                               unknown
        no provider AND no id given             unknown — see below

    **Why `degraded` is the default for "present".** Most patterns worth watching
    are the early sign of a failure rather than the failure — a controller
    resetting, a disk retrying, a service restarting itself, a certificate about
    to expire. That is CONTRACT.md's definition of amber exactly. Pass
    `-PresentState down` for the patterns that ARE the outage (`Volume shadow
    copy aborted`, a cluster resource that failed over and did not come back).
    Choosing that is the operator's judgement, declared in advance, which is the
    only way surfactor allows red without a direct check of the service.

    **The trap this file exists to handle.** `Get-WinEvent` does not return an
    empty result when nothing matches — it *raises an error*. Written the obvious
    way, a healthy box therefore reports `unknown` forever, and the one thing you
    wanted to know (that nothing is wrong) is the one thing you never see. Worse,
    the error message that distinguishes it is localised. This reporter matches
    on the error id `NoMatchingEventsFound`, which is not, and treats only that
    one as the green case. Every other error is a log we could not read, which is
    grey.

        Demo-seed node: none — the pattern you watch is yours, so give it a node
                        named for the claim ("no disk controller resets on fs01",
                        "no NPS certificate warnings"). It shades the seeded
                        Windows lamps rather than being one of them.
        Schedule:       every 5 min          expect_every: 900
                        Window:  15 min (three schedules, so a slow run misses
                                 nothing and a single event is seen three times)

    WHAT IT CANNOT CONCLUDE:

    * **That the thing is working.** Absence of an error is not evidence of
      health, and this is the single most over-read lamp on any board. A cleared
      log, a service so dead it cannot log its own failure, a logging pipeline
      that has stopped, an audit policy somebody turned off — all four look
      exactly like a quiet, healthy machine from here. Pair this node with a
      positive check of the same service (a port, a share, a task result), and
      let this one add the detail rather than carry the claim.
    * **How bad it is.** It counts events, not consequences. Ten thousand
      matches and one match are the same colour unless you set -MinCount.
    * **Anything on a box it cannot read.** Reading another machine's log needs
      RPC and the right to do it; from a jump box a firewall rule and a dead
      machine produce the same failure. Run it on the box, as a scheduled task
      under SYSTEM or as a member of Event Log Readers, and let `expect_every`
      cover the machine going away.

    Do NOT put the dead man's switch (`"on_timeout": "down"`) on a node fed by
    this reporter unless you also accept that a machine rebooting for patches
    reports nothing for four minutes.

.EXAMPLE
    $env:SURFACTOR_URL = 'http://surfactor.internal:9090'
    $env:SURFACTOR_NODE = '35'
    .\Check-EventLogPattern.ps1 -LogName System -Id 7,11,153 -WindowMinutes 15

.EXAMPLE
    A pattern that IS the outage, so it is allowed to be red:

    .\Check-EventLogPattern.ps1 -LogName Application -ProviderName 'VSS' -Id 8193 -PresentState down

.EXAMPLE
    Register it, reading the token from the task account's environment and never
    from the command line:

    schtasks /Create /SC MINUTE /MO 5 /RU SYSTEM /TN "surfactor disk errors" /TR `
      "powershell -NoProfile -ExecutionPolicy Bypass -File C:\ops\surfactor\Check-EventLogPattern.ps1"

.NOTES
    Environment (parameters default to these, so the scheduled task carries no
    arguments — see ../CONTRACT.md §Secrets):

        EVENT_LOG             log name                       default System
        EVENT_PROVIDER        provider name                  default none
        EVENT_ID              event id(s), comma-separated   default none
        EVENT_WINDOW_MINUTES  how far back to look           default 15
        EVENT_MIN_COUNT       matches that matter            default 1
        EVENT_PRESENT_STATE   degraded | down                default degraded
#>

[CmdletBinding()]
param(
    [string]$LogName = $(if ($env:EVENT_LOG) { $env:EVENT_LOG } else { 'System' }),
    [string]$ProviderName = $env:EVENT_PROVIDER,
    [int[]]$Id = $(if ($env:EVENT_ID) { $env:EVENT_ID -split ',' | ForEach-Object { [int]$_.Trim() } } else { @() }),
    [int]$WindowMinutes = $(if ($env:EVENT_WINDOW_MINUTES) { [int]$env:EVENT_WINDOW_MINUTES } else { 15 }),
    [int]$MinCount = $(if ($env:EVENT_MIN_COUNT) { [int]$env:EVENT_MIN_COUNT } else { 1 }),
    [ValidateSet('degraded', 'down')]
    [string]$PresentState = $(if ($env:EVENT_PRESENT_STATE) { $env:EVENT_PRESENT_STATE } else { 'degraded' })
)

. "$PSScriptRoot\Report-Surfactor.ps1"

exit (Invoke-SurfactorCheck {
    if (-not $ProviderName -and (-not $Id -or $Id.Count -eq 0)) {
        # A filter with neither would match every event in the log, and a busy
        # System log would then hold this node amber for ever. Refusing is the
        # honest answer; a lamp that is always amber is a lamp nobody reads.
        Write-Warning 'event log: give a provider, an id, or both — a filter that matches everything is not a check'
        return 'unknown'
    }
    if (-not (Get-Command Get-WinEvent -ErrorAction SilentlyContinue)) {
        Write-Warning 'event log: Get-WinEvent is not available on this box'
        return 'unknown'
    }

    $filter = @{ LogName = $LogName; StartTime = (Get-Date).AddMinutes(-$WindowMinutes) }
    if ($ProviderName) { $filter['ProviderName'] = $ProviderName }
    if ($Id -and $Id.Count -gt 0) { $filter['Id'] = $Id }
    $what = "$LogName" + $(if ($ProviderName) { "/$ProviderName" } else { '' }) + $(if ($Id.Count) { " id $($Id -join ',')" } else { '' })

    # Get-WinEvent RAISES on "nothing matched" rather than returning nothing, so
    # the error is inspected instead of the exception being allowed to reach
    # Invoke-SurfactorCheck (which would report unknown — grey for a healthy box,
    # for ever). NoMatchingEventsFound is an error ID and not a message, so this
    # still works on a localised Windows.
    # Read enough to settle -MinCount and no more: a window on a busy log can
    # hold thousands, and a check that reads them all to count to five is a
    # check that times out.
    $cap = [math]::Max(200, $MinCount + 1)
    $evErr = $null
    $events = @(Get-WinEvent -FilterHashtable $filter -MaxEvents $cap -ErrorAction SilentlyContinue -ErrorVariable evErr)

    if ($events.Count -eq 0) {
        if ($evErr -and $evErr.Count -gt 0 -and $evErr[0].FullyQualifiedErrorId -notlike 'NoMatchingEventsFound*') {
            Write-Warning "event log: could not read $what ($($evErr[0].Exception.Message))"
            return 'unknown'
        }
        Write-Host "event log: nothing matching $what in the last $WindowMinutes min"
        return 'up'
    }

    if ($events.Count -lt $MinCount) {
        Write-Host "event log: $($events.Count) match(es) for $what in $WindowMinutes min, under the $MinCount that matters"
        return 'up'
    }

    $newest = $events[0]
    Write-Warning "event log: $($events.Count) match(es) for $what in $WindowMinutes min; newest $($newest.TimeCreated) id $($newest.Id): $(([string]$newest.Message -split "`n")[0])"
    return $PresentState
})
