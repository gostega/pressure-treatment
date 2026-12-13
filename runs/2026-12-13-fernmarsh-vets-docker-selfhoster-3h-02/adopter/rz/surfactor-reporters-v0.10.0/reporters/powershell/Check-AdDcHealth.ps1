<#
.SYNOPSIS
    "Is this domain controller actually being a domain controller?" — dcdiag's
    own tests, read for a verdict.

.DESCRIPTION
    A DC that is up, joined and replicating can still have stopped advertising
    itself: the KDC service is down, the Netlogon share is missing, the SYSVOL
    is not shared, or the DNS registration the rest of the estate finds it by
    has lapsed. Clients then quietly fail over to another DC — or, in a small
    site, to nothing. dcdiag is the tool Microsoft ships to ask exactly this,
    and it says "passed test X" / "failed test X" in lines that can be read.

    Tests run, and what each one failing means for the lamp:

        Services      the services a DC must run (KDC, Netlogon, DNS, NTDS,
                      W32Time, …) — one stopped is a DC that is not one.
        Advertising   is this DC advertising as GC/KDC/time server, and can
                      clients find it as one — the DC's own claim to be a DC.
        NetLogons     are the SYSVOL and NETLOGON shares reachable.
        Replications  are inbound links healthy (Check-AdReplication.ps1
                      measures this better; here it only shades the verdict).

        Demo-seed node: none seeded — one node per DC ("dc01 health").
        Schedule:       every 15 min         expect_every: 2700

    Reports:

        up        every test passed.
        degraded  Replications failed and everything else passed — the DC is
                  serving, and serving data that may be going stale.
        down      Services, Advertising or NetLogons failed. dcdiag ran, asked
                  the DC to prove it is a DC, and it could not. A check that
                  ran and failed — red is earned.
        unknown   dcdiag is not installed (it is on every DC and in RSAT); the
                  target could not be contacted; or the output carried no
                  passed/failed lines at all, which means it never got as far
                  as testing.

    WHAT IT CANNOT CONCLUDE: anything about a DC it cannot reach. "Could not
    contact" is `unknown`, not `down`: from a jump box, a dead WAN link and a
    dead DC look the same, and the network stops on the path already own the
    first. Run it ON each DC as a scheduled task under SYSTEM and that
    ambiguity goes away — the host is either running the test or it is silent,
    and silence is what `expect_every` is for.

    It also says nothing about whether the directory's DATA is right — only
    that the machinery serving it is running. Replication currency is
    Check-AdReplication.ps1; ticket issuance is Check-AdKerberosTicket.ps1.

.EXAMPLE
    $env:SURFACTOR_URL = 'http://surfactor.internal:9090'
    $env:SURFACTOR_NODE = '45'
    .\Check-AdDcHealth.ps1

.NOTES
    Environment (parameters default to these — see ../CONTRACT.md §Secrets):

        AD_DC          the DC to test                    default this machine
        AD_DCDIAG_TESTS comma-separated dcdiag tests     default Services,Advertising,NetLogons,Replications
#>

[CmdletBinding()]
param(
    [string]$Dc = $(if ($env:AD_DC) { $env:AD_DC } else { $env:COMPUTERNAME }),
    [string[]]$Tests = $(if ($env:AD_DCDIAG_TESTS) { $env:AD_DCDIAG_TESTS -split ',' } else { @('Services', 'Advertising', 'NetLogons', 'Replications') })
)

. "$PSScriptRoot\Report-Surfactor.ps1"

# The tests whose failure means "not a DC right now". Replications is the one
# left out on purpose: a DC with a stale partner is still answering logons.
$script:Fatal = @('Services', 'Advertising', 'NetLogons')

exit (Invoke-SurfactorCheck {
    if (-not (Get-Command dcdiag.exe -ErrorAction SilentlyContinue)) {
        Write-Warning 'dc health: dcdiag is not available (it ships on every DC and with RSAT)'
        return 'unknown'
    }

    $args = @("/s:$Dc") + ($Tests | ForEach-Object { "/test:$_" })
    $out = & dcdiag.exe @args 2>&1 | Out-String

    # dcdiag's exit code says nothing useful; the lines do. English-locale
    # wording — a localised Windows prints "hat den Test … bestanden" and this
    # reporter reports `unknown` there rather than guessing, which is the right
    # side to fail on.
    $passed = @([regex]::Matches($out, '(?im)passed test (\S+)') | ForEach-Object { $_.Groups[1].Value })
    $failed = @([regex]::Matches($out, '(?im)failed test (\S+)') | ForEach-Object { $_.Groups[1].Value })

    if ($passed.Count -eq 0 -and $failed.Count -eq 0) {
        # No test ran to a verdict: the DC could not be contacted, access was
        # denied, or this is not the wording we can read.
        $first = ($out -split "`r?`n" | Where-Object { $_.Trim() } | Select-Object -First 3) -join ' / '
        Write-Warning "dc health: dcdiag reached no verdict for $Dc ($first)"
        return 'unknown'
    }

    foreach ($t in $failed) { Write-Warning "dc health: $Dc failed $t" }

    if ($failed.Count -eq 0) {
        Write-Host "dc health: $Dc passed $($passed -join ', ')"
        return 'up'
    }

    $fatal = @($failed | Where-Object { $script:Fatal -contains $_ })
    if ($fatal.Count -gt 0) {
        Write-Warning "dc health: $Dc is not serving as a DC — failed $($fatal -join ', ')"
        return 'down'
    }

    Write-Warning "dc health: $Dc is serving but failed $($failed -join ', ')"
    return 'degraded'
})
