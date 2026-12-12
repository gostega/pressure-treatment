<#
.SYNOPSIS
    "Is NPS still granting access to real users?" — the honest Windows RADIUS
    check, read from the NPS server's own Security log.

.DESCRIPTION
    Run this ON the NPS server. It counts audit events in a recent window:

        6272  Network Policy Server granted access to a user
        6273  Network Policy Server denied access to a user

    and reports:

        up        at least one 6272 in the window. Somebody authenticated. The
                  policy engine, the connection request policy and the identity
                  store behind it all worked, for a real user, minutes ago.
        degraded  6273s and no 6272s. Every authentication we can see was
                  refused. That is the shape of a broken directory connection, an
                  expired server certificate or a policy someone edited at 17:55
                  — and it is amber, not red, because a window full of denials
                  can also be one laptop with a stale password.
        unknown   no events of either kind in the window; or the Security log
                  could not be read.

    WHAT THIS IS NOT: a synthetic test. It measures TRAFFIC. A quiet Sunday
    produces no events and reports `unknown`, which is right — nobody tried, so
    nothing was proved either way — but it means this reporter cannot tell you the
    service is healthy when nobody is using it, and it cannot tell you the
    service is broken before the first user finds out. It is the honest Windows
    answer because Windows ships no client-side RADIUS test tool at all.

    For an actual synthetic authentication, in order of preference:

      * reporters/bash/radius-auth.sh — radclient, from any Linux box (including a
        container) that is a configured NAS client of this server. Automated,
        every five minutes, and it proves the server accepts a login.
      * reporters/bash/radius-8021x.sh — eapol_test, the full PEAP/MSCHAPv2
        exchange, if your estate is 802.1X.
      * NTRadPing (Novell/MasterSoft, still the standard Windows tool) — a GUI
        that sends one Access-Request from a Windows box. Manual: point it at
        this server, give it the shared secret of a NAS client entry you have
        created for the machine running it, send a test user, and read the
        Access-Accept. Good for proving a change by hand; not a probe.

    Set `expect_every` on the node so the board notices when the scheduled task
    stops. Do NOT set the dead man's switch on a node fed by this reporter: it
    reports `unknown` legitimately every quiet night, and `"on_timeout": "down"`
    would turn a normal weekend into a red lamp.

        Demo-seed node: "RADIUS accepts auth" (VPN access stop 3, Staff Wi-Fi stop 3)
        Schedule:       every 5 min          expect_every: 900
        Window:         15 min (three schedules, so a slow run misses nothing)

    Needs the right to read the Security log — run the scheduled task as
    SYSTEM, or as a member of Event Log Readers. Without it the reporter reports
    `unknown`, never `down`: a permission we do not have says nothing about
    whether anyone authenticated.

.EXAMPLE
    $env:SURFACTOR_URL = 'http://surfactor.internal:9090'
    $env:SURFACTOR_NODE = '31'
    .\Radius-NpsAccepts.ps1

.EXAMPLE
    Register it, reading the token from the task account's environment and never
    from the command line:

    schtasks /Create /SC MINUTE /MO 5 /RU SYSTEM /TN "surfactor nps accepts" /TR `
      "powershell -NoProfile -ExecutionPolicy Bypass -File C:\ops\surfactor\Radius-NpsAccepts.ps1"

.NOTES
    Environment (parameters default to these, so the scheduled task carries no
    arguments — see ../CONTRACT.md §Secrets):

        NPS_WINDOW_MINUTES   how far back to look          default 15
        NPS_SERVER           read another box's log        default this machine
#>

[CmdletBinding()]
param(
    [int]$WindowMinutes = $(if ($env:NPS_WINDOW_MINUTES) { [int]$env:NPS_WINDOW_MINUTES } else { 15 }),

    # Reading remotely needs RPC to the target's event log and the rights to go
    # with it. The supported deployment is local — this exists for the estate
    # where nothing may be installed on the NPS server itself.
    [string]$NpsServer = $env:NPS_SERVER
)

. "$PSScriptRoot\Report-Surfactor.ps1"

exit (Invoke-SurfactorCheck {
    $filter = @{
        LogName   = 'Security'
        Id        = 6272, 6273
        StartTime = (Get-Date).AddMinutes(-$WindowMinutes)
    }
    # Not $args: that is an automatic variable in PowerShell and binding over
    # it is one of the quieter ways to break a script on someone else's box.
    $query = @{ FilterHashtable = $filter; ErrorAction = 'Stop' }
    if ($NpsServer) { $query['ComputerName'] = $NpsServer }

    try {
        $events = @(Get-WinEvent @query)
    } catch [System.Exception] {
        # Get-WinEvent throws rather than returning nothing when no event
        # matches, so "no events" arrives here as an exception and has to be
        # told apart from "we could not read the log". Both are unknown; only
        # the message differs, and the message is what someone will read at
        # 03:00.
        if ($_.Exception.Message -match 'No events were found') {
            Write-Host "nps: no 6272 or 6273 in the last $WindowMinutes min — nobody tried"
            return 'unknown'
        }
        Write-Warning "nps: cannot read the Security log ($($_.Exception.Message))"
        return 'unknown'
    }

    $granted = @($events | Where-Object { $_.Id -eq 6272 }).Count
    $denied = @($events | Where-Object { $_.Id -eq 6273 }).Count

    if ($granted -gt 0) {
        Write-Host "nps: $granted granted, $denied denied in the last $WindowMinutes min"
        return 'up'
    }
    if ($denied -gt 0) {
        Write-Warning "nps: $denied denied and NOTHING granted in the last $WindowMinutes min"
        return 'degraded'
    }

    # Reached only if the filter matched events that are neither id — belt and
    # braces, because a silent $null here would be read as $false and $false is
    # a red lamp nobody earned.
    Write-Host "nps: no granted or denied events in the last $WindowMinutes min"
    return 'unknown'
})
