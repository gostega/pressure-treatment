<#
.SYNOPSIS
    "Is a KDC actually issuing Kerberos tickets?" — asked by requesting one.

.DESCRIPTION
    Not "is 88/tcp open", and not "did this session get a ticket at logon three
    weeks ago". The check purges this logon session's ticket cache and asks for
    a fresh TGT, so the answer is about the KDC now.

        klist purge                  empty this session's cache
        klist get krbtgt/<REALM>     ask the KDC for a ticket

        Demo-seed node: "Active Directory: Kerberos ticket issued"
                        (Staff sign-in stop 5, File shares stop 4,
                         HR self-service stop 4)
        Schedule:       every 5 min          expect_every: 900

    Reports:

        up        a ticket came back and klist can see it in the cache. The KDC
                  is running, the account is valid, the keys match and the
                  clocks agree — the whole sign-in front door.
        down      the KDC answered and refused: principal unknown, account
                  disabled, locked out, expired, or its keys no longer match.
                  Domain logons using that account will fail too.
        unknown   no KDC could be contacted; klist is missing; clock skew.

    ── READ THIS BEFORE SCHEDULING IT ──────────────────────────────────────

    `klist purge` destroys the ticket cache of the LOGON SESSION IT RUNS IN.
    Run it in your own interactive session and you will invalidate your own
    tickets: open SMB sessions drop, the next admin tool re-authenticates, and
    if anything about the domain is unhealthy at that moment you have just made
    your own day worse. Run it as a SCHEDULED TASK under a dedicated service
    account or SYSTEM, which gets its own logon session and its own cache.

    Set AD_KLIST_PURGE=0 to skip the purge if your estate forbids it. The check
    still asks for the ticket, but a cached one may answer, so a dead KDC can
    look healthy for the life of the ticket. The purge is what makes this a
    test rather than a memory.

    WHAT IT CANNOT CONCLUDE: nothing about LDAP (Check-AdLdapBind.ps1), nothing
    about replication (Check-AdReplication.ps1), and nothing about any principal
    other than the one it runs as. An unreachable KDC is `unknown`, not `down` —
    from this host we cannot tell "the directory is gone" from "our switch is
    gone", and the network stops upstream on the path already own that failure.

.EXAMPLE
    $env:SURFACTOR_URL = 'http://surfactor.internal:9090'
    $env:SURFACTOR_NODE = '44'
    .\Check-AdKerberosTicket.ps1

.EXAMPLE
    schtasks /Create /SC MINUTE /MO 5 /RU SYSTEM /TN "surfactor kerberos" /TR `
      "powershell -NoProfile -ExecutionPolicy Bypass -File C:\ops\surfactor\Check-AdKerberosTicket.ps1"

.NOTES
    Environment (parameters default to these — see ../CONTRACT.md §Secrets):

        AD_REALM          Kerberos realm, UPPERCASE   default $env:USERDNSDOMAIN
        AD_KLIST_PURGE    0 to skip the purge         default 1
#>

[CmdletBinding()]
param(
    [string]$Realm = $(if ($env:AD_REALM) { $env:AD_REALM } else { $env:USERDNSDOMAIN }),
    [bool]$Purge = $(if ($env:AD_KLIST_PURGE -eq '0') { $false } else { $true })
)

. "$PSScriptRoot\Report-Surfactor.ps1"

exit (Invoke-SurfactorCheck {
    if (-not $Realm) {
        Write-Warning 'kerberos: no realm given and $env:USERDNSDOMAIN is empty — not domain-joined?'
        return 'unknown'
    }
    if (-not (Get-Command klist.exe -ErrorAction SilentlyContinue)) {
        Write-Warning 'kerberos: klist.exe is not available'
        return 'unknown'
    }

    $realm = $Realm.ToUpperInvariant()

    if ($Purge) {
        # Its output is noise and its failure is not a verdict about the KDC:
        # if the cache cannot be purged we simply have a weaker test, and the
        # `get` below is still the thing being measured.
        & klist.exe purge 2>&1 | Out-Null
    }

    $out = & klist.exe get "krbtgt/$realm" 2>&1 | Out-String
    $code = $LASTEXITCODE

    if ($code -eq 0 -and $out -match 'krbtgt/') {
        Write-Host "kerberos: the KDC issued a ticket for krbtgt/$realm"
        return 'up'
    }

    # klist prints the Windows/Kerberos error name. Sort them by who the error
    # is actually about: the KDC saying no is a check that ran; everything else
    # is a check that could not run.
    switch -Regex ($out) {
        'KDC_ERR_C_PRINCIPAL_UNKNOWN|KDC_ERR_CLIENT_REVOKED|KDC_ERR_KEY_EXPIRED|KDC_ERR_POLICY|KDC_ERR_PREAUTH_FAILED|KDC_ERR_ETYPE_NOTSUPP|0x8009033[0-9a-f]' {
            Write-Warning "kerberos: the KDC refused to issue a ticket for krbtgt/$realm"
            return 'down'
        }
        'Clock skew|KRB_AP_ERR_SKEW|0x80090324' {
            Write-Warning 'kerberos: clock skew — THIS host''s time is wrong, not the KDC'
            return 'unknown'
        }
        'cannot be contacted|no logon servers|0x8009030[cC]|KDC_ERR_S_PRINCIPAL_UNKNOWN|domain either does not exist' {
            Write-Warning "kerberos: no KDC could be contacted for $realm (DNS or routing — see the upstream stops)"
            return 'unknown'
        }
    }

    Write-Warning "kerberos: klist get reached no verdict (exit $code)"
    return 'unknown'
})
