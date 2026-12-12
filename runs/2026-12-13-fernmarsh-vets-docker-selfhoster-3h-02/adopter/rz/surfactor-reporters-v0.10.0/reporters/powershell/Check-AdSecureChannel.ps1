<#
.SYNOPSIS
    "Is this machine's trust with the domain still intact?" — the secure
    channel, checked from the member server itself.

.DESCRIPTION
    A machine account's password rotates every 30 days. A restored snapshot, a
    cloned VM, a long-powered-off server or a clock that ran backwards leaves
    the host holding a password the directory no longer accepts. The symptom is
    "the trust relationship between this workstation and the primary domain
    failed" at 07:55 on a Monday, and by then it is an outage.

    Test-ComputerSecureChannel asks the DC whether our machine account password
    still works. `nltest /sc_verify:<domain>` asks the same thing and is used as
    the fallback, because PowerShell 7 dropped Test-ComputerSecureChannel — a
    box with only pwsh installed would otherwise get no check at all.

        Demo-seed node: none — this one is per-host. Give it a node named for
                        the host ("app01 domain trust"). The seeded directory
                        nodes are about the DIRECTORY, and one broken trust is
                        not an Active Directory outage.
        Schedule:       hourly              expect_every: 7200

    Reports:

        up        the DC confirmed our machine account password.
        down      the DC answered and rejected it. The trust is broken and
                  everything on this host that depends on the domain will fail.
                  Fix: Test-ComputerSecureChannel -Repair -Credential (…), or
                  reset the account and rejoin.
        unknown   no DC could be contacted; this machine is not domain-joined;
                  neither the cmdlet nor nltest is available.

    WHAT IT CANNOT CONCLUDE: anything about the health of Active Directory. It
    is a statement about ONE host's credential. If every host's trust lamp turns
    red at once you are looking at a directory problem — but that is you reading
    the board, not this reporter claiming it. An unreachable DC is `unknown` for
    the same reason: from here we cannot tell a broken trust from a broken
    switch, and the network stops on the path already own that failure.

    Run it as a scheduled task under SYSTEM: the machine account is the identity
    being tested, and SYSTEM is it.

.EXAMPLE
    $env:SURFACTOR_URL = 'http://surfactor.internal:9090'
    $env:SURFACTOR_NODE = '42'
    .\Check-AdSecureChannel.ps1

.NOTES
    Environment (parameters default to these — see ../CONTRACT.md §Secrets):

        AD_DOMAIN   the domain to verify against   default $env:USERDNSDOMAIN
#>

[CmdletBinding()]
param(
    [string]$Domain = $(if ($env:AD_DOMAIN) { $env:AD_DOMAIN } else { $env:USERDNSDOMAIN })
)

. "$PSScriptRoot\Report-Surfactor.ps1"

exit (Invoke-SurfactorCheck {
    if (Get-Command Test-ComputerSecureChannel -ErrorAction SilentlyContinue) {
        try {
            # -ErrorAction Stop matters: without it a failure to reach a DC
            # returns $false, and $false would be read as `down` — a red lamp
            # for a network fault. The exception path is the honest one.
            if (Test-ComputerSecureChannel -ErrorAction Stop) {
                Write-Host 'secure channel: the domain confirmed this machine account'
                return 'up'
            }
            Write-Warning 'secure channel: BROKEN — the domain rejected this machine account'
            return 'down'
        } catch {
            Write-Warning "secure channel: could not be verified ($($_.Exception.Message))"
            return 'unknown'
        }
    }

    # PowerShell 7 has no Test-ComputerSecureChannel. nltest ships with Windows
    # and with RSAT, and says the same thing in a line we can read.
    if (-not (Get-Command nltest.exe -ErrorAction SilentlyContinue)) {
        Write-Warning 'secure channel: neither Test-ComputerSecureChannel nor nltest is available'
        return 'unknown'
    }
    if (-not $Domain) {
        Write-Warning 'secure channel: no domain given and $env:USERDNSDOMAIN is empty — not domain-joined?'
        return 'unknown'
    }

    $out = & nltest.exe "/sc_verify:$Domain" 2>&1 | Out-String

    # "Trust Verification Status = 0 0x0 NERR_Success" is the line that matters.
    # A non-zero status is the DC's answer; anything else means nltest never got
    # one, whatever its exit code said.
    if ($out -match 'Trust Verification Status\s*=\s*0\b') {
        Write-Host "secure channel: nltest verified the trust with $Domain"
        return 'up'
    }
    if ($out -match 'Trust Verification Status\s*=\s*(\S+)') {
        Write-Warning "secure channel: BROKEN — nltest reports status $($Matches[1]) against $Domain"
        return 'down'
    }
    Write-Warning "secure channel: nltest reached no verdict against $Domain"
    return 'unknown'
})
