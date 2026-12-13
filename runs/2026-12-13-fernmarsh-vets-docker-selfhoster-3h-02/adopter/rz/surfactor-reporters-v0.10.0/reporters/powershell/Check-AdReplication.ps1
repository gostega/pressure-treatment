<#
.SYNOPSIS
    "Is this domain controller's copy of the directory current?" — replication,
    measured as how long ago each partner last succeeded.

.DESCRIPTION
    A DC can issue tickets (Check-AdKerberosTicket.ps1) and answer binds
    (Check-AdLdapBind.ps1) all day while serving data that is three days old:
    the password reset that "did not take", the group membership that works in
    one office and not the other, the new starter who can log in at head office
    only. Replication is the check that catches the directory going stale before
    a person does.

    Two sources, tried in order — the first that is available answers:

      * Get-ADReplicationPartnerMetadata (the ActiveDirectory RSAT module) —
        structured, per partner, per partition: last success, last failure,
        consecutive failures.
      * repadmin /showrepl <dc> /csv — ships on every DC and with RSAT, and
        the CSV form is the one output of repadmin that is safe to parse
        (`/replsummary` is a human table and changes shape with the locale).

    Both are read for the same three facts per inbound link: when did it last
    succeed, is it failing now, and how many times in a row.

        Demo-seed node: "Badge DB replicating"-style freshness — give each DC
                        its own node ("dc01 replication"); this is a statement
                        about ONE DC's inbound links.
        Schedule:       every 15 min         expect_every: 2700

    Reports:

        up        every inbound link has succeeded within AD_REPL_MAX_MINUTES
                  and none is in a failing state.
        degraded  at least one link is stale or failing, but at least one is
                  still succeeding. The DC is receiving changes from somewhere;
                  part of the estate is not reaching it.
        down      every inbound link is failing or stale. This DC is cut off
                  and everything it answers is aging. A check that ran and
                  found the thing broken — red is earned.
        unknown   neither tool is available; the DC could not be queried; the
                  output could not be read; or this DC has NO partners (a
                  single-DC domain has nothing to replicate — that is not a
                  fault and it is not health either).

    WHAT IT CANNOT CONCLUDE: anything about the OTHER direction (whether this
    DC's changes reach its partners — run the reporter on each DC and the board
    has both), and anything about a DC it cannot query at all. "Could not
    contact dc02" is `unknown` for dc02, not `down`: the network stops on the
    path own that failure, and a red lamp on the directory for a broken WAN is
    exactly the false positive spec §0 forbids.

    The threshold is yours to set: AD_REPL_MAX_MINUTES defaults to 60, which is
    three intra-site cycles and a comfortable margin for a 15-minute inter-site
    schedule. Set it per DC if a hub-and-spoke site replicates hourly.

.EXAMPLE
    $env:SURFACTOR_URL = 'http://surfactor.internal:9090'
    $env:SURFACTOR_NODE = '44'
    .\Check-AdReplication.ps1

.EXAMPLE
    Point it at another DC from a jump box with RSAT:

    $env:AD_DC = 'dc02.corp.example'
    .\Check-AdReplication.ps1

.NOTES
    Environment (parameters default to these — see ../CONTRACT.md §Secrets):

        AD_DC                 the DC whose inbound links to read   default this machine
        AD_REPL_MAX_MINUTES   oldest acceptable last success       default 60
#>

[CmdletBinding()]
param(
    [string]$Dc = $(if ($env:AD_DC) { $env:AD_DC } else { $env:COMPUTERNAME }),
    [int]$MaxMinutes = $(if ($env:AD_REPL_MAX_MINUTES) { [int]$env:AD_REPL_MAX_MINUTES } else { 60 })
)

. "$PSScriptRoot\Report-Surfactor.ps1"

# Turn a list of links — each @{ Partner; LastSuccess; Failing } — into the
# verdict. Kept as a function so both sources feed one rule, and so the rule
# is the only thing a reviewer has to read.
function Judge-Links {
    param([object[]]$Links, [int]$MaxMinutes)

    if (-not $Links -or $Links.Count -eq 0) {
        Write-Host "replication: $Dc has no inbound partners — a single DC has nothing to replicate"
        return 'unknown'
    }

    $cutoff = (Get-Date).AddMinutes(-$MaxMinutes)
    $bad = @($Links | Where-Object { $_.Failing -or -not $_.LastSuccess -or $_.LastSuccess -lt $cutoff })
    $good = $Links.Count - $bad.Count

    foreach ($l in $bad) {
        $when = if ($l.LastSuccess) { $l.LastSuccess.ToString('u') } else { 'never' }
        Write-Warning "replication: $($l.Partner) — last success $when$(if ($l.Failing) { ', failing now' })"
    }

    if ($bad.Count -eq 0) {
        Write-Host "replication: all $($Links.Count) inbound links to $Dc succeeded within $MaxMinutes min"
        return 'up'
    }
    if ($good -gt 0) {
        Write-Warning "replication: $($bad.Count) of $($Links.Count) inbound links to $Dc are stale or failing"
        return 'degraded'
    }
    Write-Warning "replication: EVERY inbound link to $Dc is stale or failing — this DC is cut off"
    return 'down'
}

exit (Invoke-SurfactorCheck {

    # ── Source 1: the AD module ────────────────────────────────────────────
    if (Get-Command Get-ADReplicationPartnerMetadata -ErrorAction SilentlyContinue) {
        try {
            $meta = @(Get-ADReplicationPartnerMetadata -Target $Dc -Scope Server -ErrorAction Stop)
        } catch {
            # The module is here and the DC did not answer: we could not ask.
            Write-Warning "replication: could not query $Dc ($($_.Exception.Message))"
            return 'unknown'
        }
        $links = @($meta | ForEach-Object {
            @{
                Partner     = "$($_.Partner -replace '^.*?CN=NTDS Settings,CN=([^,]+),.*$', '$1') [$($_.Partition)]"
                LastSuccess = $_.LastReplicationSuccess
                Failing     = ($_.ConsecutiveReplicationFailures -gt 0)
            }
        })
        return (Judge-Links -Links $links -MaxMinutes $MaxMinutes)
    }

    # ── Source 2: repadmin /showrepl /csv ──────────────────────────────────
    if (-not (Get-Command repadmin.exe -ErrorAction SilentlyContinue)) {
        Write-Warning 'replication: neither the ActiveDirectory module nor repadmin is available (install RSAT)'
        return 'unknown'
    }

    $raw = & repadmin.exe /showrepl $Dc /csv 2>&1 | Out-String
    if ($LASTEXITCODE -ne 0 -or $raw -notmatch 'Source DSA') {
        # repadmin ran and did not produce its table: the DC was unreachable,
        # access was denied, or the name did not resolve. Not a verdict.
        Write-Warning "replication: repadmin reached no answer from $Dc (exit $LASTEXITCODE)"
        return 'unknown'
    }

    try {
        $rows = @($raw | ConvertFrom-Csv)
    } catch {
        Write-Warning "replication: could not parse repadmin's CSV ($($_.Exception.Message))"
        return 'unknown'
    }

    $links = @($rows | ForEach-Object {
        $last = $null
        if ($_.'Last Success Time' -and $_.'Last Success Time' -ne '0') {
            try { $last = [datetime]$_.'Last Success Time' } catch { $last = $null }
        }
        @{
            Partner     = "$($_.'Source DSA') [$($_.'Naming Context')]"
            LastSuccess = $last
            Failing     = ([int]$_.'Number of Failures' -gt 0)
        }
    })
    return (Judge-Links -Links $links -MaxMinutes $MaxMinutes)
})
