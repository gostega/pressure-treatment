<#
.SYNOPSIS
    "Does the directory bind and answer an LDAP query?" — over LDAP itself, not
    over the web service.

.DESCRIPTION
    Everything that is not Kerberos reaches Active Directory over LDAP: the
    RADIUS server looking a user up, the VPN's group check, the HR app's login,
    the printer's address book. A DC can be issuing Kerberos tickets while LDAP
    refuses binds — different service, different port, different failure.

    This uses System.DirectoryServices (a plain LDAP bind and search) on
    purpose, and NOT Get-ADUser:

      * Get-ADUser talks to the AD Web Services on 9389, not to LDAP on 389. It
        can succeed while LDAP is broken and fail while LDAP is fine, so it does
        not answer the question this node's name asks.
      * It needs RSAT, which is not installed on the member servers where you
        most want a reporter.

    Get-ADUser -Server <dc> is still the right tool for a human diagnosing
    something by hand. It is the wrong tool for this lamp.

        Demo-seed node: "Active Directory: LDAP bind" (Staff Wi-Fi stop 4)
        Schedule:       every 5 min          expect_every: 900

    Reports:

        up        the bind succeeded and the search returned an object.
        degraded  the bind succeeded and the search returned NOTHING. The
                  service works; what we expect to be there is not visible.
                  A failed replica, an ACL change, a deleted probe object —
                  going wrong without being unusable.
        down      the server answered and REFUSED the bind (bad credentials).
        unknown   nothing answered, the server is not operational, the path we
                  were given does not exist, or the assembly will not load.

    WHAT IT CANNOT CONCLUDE: the health of the OTHER domain controllers. Point
    LdapPath at one DC and you check that DC; point it at the domain and you
    check whichever one DNS hands you, which is a different check on different
    days. For per-DC lamps, one node and one LdapPath each. It says nothing
    about replication currency either — a DC can bind and search happily while
    serving three-day-old data (Check-AdReplication.ps1).

    Credentials: leave BindUser empty and the bind runs as the task's own
    identity — under SYSTEM that is the machine account, which needs no secret
    stored anywhere and is the honest thing to test. Where you must use an
    account, give it a dedicated one with no rights beyond reading the object it
    queries and exempt it from password expiry: `down` means "the directory
    refused this account", which is only news about the directory while the
    account itself is sound.

.EXAMPLE
    $env:SURFACTOR_URL = 'http://surfactor.internal:9090'
    $env:SURFACTOR_NODE = '45'
    $env:AD_LDAP_PATH = 'LDAP://dc01.corp.example/DC=corp,DC=example'
    .\Check-AdLdapBind.ps1

.NOTES
    Environment (parameters default to these — see ../CONTRACT.md §Secrets):

        AD_LDAP_PATH       LDAP://<dc>/<base DN>   required
        AD_LDAP_FILTER     LDAP filter             default (objectClass=*)
        AD_BIND_USER       DOMAIN\user or UPN      default: run as this identity
        AD_BIND_PASSWORD   its password
        AD_LDAP_SSL        1 to require LDAPS/sealing
        AD_LDAP_TIMEOUT    seconds                 default 10
#>

[CmdletBinding()]
param(
    [string]$LdapPath = $env:AD_LDAP_PATH,
    [string]$Filter = $(if ($env:AD_LDAP_FILTER) { $env:AD_LDAP_FILTER } else { '(objectClass=*)' }),
    [string]$BindUser = $env:AD_BIND_USER,
    [string]$BindPassword = $env:AD_BIND_PASSWORD,
    [switch]$UseSsl = ($env:AD_LDAP_SSL -eq '1'),
    [int]$TimeoutSeconds = $(if ($env:AD_LDAP_TIMEOUT) { [int]$env:AD_LDAP_TIMEOUT } else { 10 })
)

. "$PSScriptRoot\Report-Surfactor.ps1"

exit (Invoke-SurfactorCheck {
    if (-not $LdapPath) {
        Write-Warning 'ldap: AD_LDAP_PATH is not set (e.g. LDAP://dc01.corp.example/DC=corp,DC=example)'
        return 'unknown'
    }
    if ($BindUser -and -not $BindPassword) {
        Write-Warning 'ldap: AD_BIND_USER is set but AD_BIND_PASSWORD is not'
        return 'unknown'
    }

    # SecureSocketsLayer forces LDAPS; Secure alone is Kerberos sign-and-seal,
    # which is what a domain member normally does and what a hardened DC
    # requires. Sealing is the default here for that reason.
    $auth = [System.DirectoryServices.AuthenticationTypes]::Secure
    if ($UseSsl) {
        $auth = $auth -bor [System.DirectoryServices.AuthenticationTypes]::SecureSocketsLayer
    }

    $root = $null
    $searcher = $null
    try {
        Add-Type -AssemblyName System.DirectoryServices -ErrorAction Stop

        $root = if ($BindUser) {
            New-Object System.DirectoryServices.DirectoryEntry($LdapPath, $BindUser, $BindPassword, $auth)
        } else {
            New-Object System.DirectoryServices.DirectoryEntry($LdapPath, $null, $null, $auth)
        }

        # DirectoryEntry is lazy: nothing goes on the wire until a property is
        # touched. Reading distinguishedName IS the bind, and its exception is
        # the verdict — a check that never opened a socket would otherwise
        # report `up` for a dead DC.
        $bound = $root.distinguishedName

        $searcher = New-Object System.DirectoryServices.DirectorySearcher($root)
        $searcher.Filter = $Filter
        $searcher.SearchScope = [System.DirectoryServices.SearchScope]::Base
        $searcher.ClientTimeout = [TimeSpan]::FromSeconds($TimeoutSeconds)
        $searcher.ServerTimeLimit = [TimeSpan]::FromSeconds($TimeoutSeconds)
        $searcher.PropertiesToLoad.Add('distinguishedName') | Out-Null
        $found = $searcher.FindOne()

        if ($null -ne $found) {
            Write-Host "ldap: bound to $LdapPath and read $bound"
            return 'up'
        }
        Write-Warning "ldap: bound to $LdapPath but $Filter matched nothing"
        return 'degraded'
    } catch [System.DirectoryServices.DirectoryServicesCOMException] {
        # The directory answered with an LDAP result. 49 is a refused bind — a
        # check that ran. Everything else here is our configuration or their
        # unreachability, and neither is evidence about the service.
        if ($_.Exception.ExtendedError -eq 49 -or $_.Exception.Message -match 'Invalid credentials|logon failure') {
            Write-Warning 'ldap: the directory REFUSED the bind (invalid credentials)'
            return 'down'
        }
        Write-Warning "ldap: no verdict ($($_.Exception.Message))"
        return 'unknown'
    } catch {
        # "The server is not operational" is what .NET says for a DC that is
        # not there, a name that will not resolve and a port that is filtered.
        # All three are silence, and silence is grey.
        if ($_.Exception.Message -match 'Invalid credentials|logon failure|user name or password') {
            Write-Warning 'ldap: the directory REFUSED the bind (invalid credentials)'
            return 'down'
        }
        Write-Warning "ldap: could not query $LdapPath ($($_.Exception.Message))"
        return 'unknown'
    } finally {
        if ($searcher) { $searcher.Dispose() }
        if ($root) { $root.Dispose() }
    }
})
