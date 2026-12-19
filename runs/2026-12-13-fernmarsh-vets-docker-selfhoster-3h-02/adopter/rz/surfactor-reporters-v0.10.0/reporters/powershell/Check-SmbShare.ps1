<#
.SYNOPSIS
    "Can a client actually use this share?" — an SMB canary, run from a client
    and not from the file server.

.DESCRIPTION
    A file server answers ping, its Server service is Running, and the share
    still will not open: the volume behind it is offline, the SMB session limit
    is exhausted, a witness failover half-happened, DFS is pointing at the dead
    member. The only check that settles it is the one a user makes — open the
    path.

    It is done in two steps on purpose, because the two steps fail differently:

        1. resolve the server name out of the UNC path
             fails                            unknown — we never got to ask
        2. list the path (and read the canary file, if one is named)
             listed                           up
             canary missing or read back wrong down — see below
             the server answered with an error down — we asked; the answer was no
             ACCESS DENIED                     unknown — see below
             the path is not a UNC path        unknown

    **Access denied is `unknown`, and this is the one to understand.** It looks
    like a hard, immediate, unambiguous answer from the server, and it is — but
    it is an answer about *us*, not about the service. A task account whose
    password expired, a machine account whose Kerberos ticket will not issue, an
    ACL somebody tightened on Friday: in every one of those the file server
    answered, answered fast, and is serving everybody else perfectly. Turning
    that into a red lamp puts an outage on the wall for a healthy server, and
    then the next real outage is the one nobody believes. Grey says "this
    reporter cannot see the share any more", which is the true statement and the
    one that gets debugged in five minutes.

    **A named canary file that is missing IS `down`.** That asymmetry is
    deliberate: naming a canary is you extending the node's claim from *the share
    lists* to *this file is readable on this share*, and a check that ran and
    found the claim false is exactly what red is for. If you would rather a
    deleted file were a data problem and not a service problem, do not name one —
    the listing on its own is the service check.

        Demo-seed node: "File server SMB responding" (File shares, stop 5)
        Schedule:       every 2 min          expect_every: 420

    WHAT IT CANNOT CONCLUDE:

    * **Whether a real user can get in.** It checks the share as the account the
      scheduled task runs as. Under SYSTEM that is the *machine* account, so
      grant the computer object (DOMAIN\HOST$) read on the canary, or run the
      task as a dedicated service account — otherwise your first run is a grey
      lamp and an hour of confusion.
    * **Anything, if you run it on the file server.** Loopback SMB is a
      different code path from a client over the wire, and it stays healthy
      through exactly the failures worth catching. Run it from a client, ideally
      one on the same site as the users the path is drawn for.
    * **That writes work**, unless -Write is given. It is off by default because
      a reporter that writes every two minutes fills a share slowly, appears in
      every audit trail, and wakes the DLP scanner. Turn it on where writeability
      is the thing that matters — and give that its own node.

    There is no timeout parameter: a hung SMB call is hung inside Windows and no
    argument here stops it. Set "Stop the task if it runs longer than" on the
    scheduled task instead. A killed run reports nothing, the node goes stale,
    and stale is grey — which is the correct answer for a check that never
    finished.

.EXAMPLE
    $env:SURFACTOR_URL = 'http://surfactor.internal:9090'
    $env:SURFACTOR_NODE = '27'
    .\Check-SmbShare.ps1 -Path \\fs01\data -CanaryFile .surfactor-canary.txt

.EXAMPLE
    Register it, reading the token from the task account's environment and never
    from the command line:

    schtasks /Create /SC MINUTE /MO 2 /RU SYSTEM /TN "surfactor fs01 data" /TR `
      "powershell -NoProfile -ExecutionPolicy Bypass -File C:\ops\surfactor\Check-SmbShare.ps1"

.NOTES
    Environment (parameters default to these, so the scheduled task carries no
    arguments — see ../CONTRACT.md §Secrets):

        SMB_PATH      the UNC path to check              no default (required)
        SMB_CANARY    a file under it to read back       default none
        SMB_WRITE     1 to write the canary and read it  default off
#>

[CmdletBinding()]
param(
    [string]$Path = $env:SMB_PATH,
    [string]$CanaryFile = $env:SMB_CANARY,
    [switch]$Write = $($env:SMB_WRITE -eq '1')
)

. "$PSScriptRoot\Report-Surfactor.ps1"

function Test-SurfactorAccessDenied {
    <#
    .SYNOPSIS
        Is this error record an access denial, however deeply it is wrapped?
    .DESCRIPTION
        A .NET method called from PowerShell throws a MethodInvocationException
        carrying the real exception underneath, and how many layers deep it sits
        differs between Windows PowerShell 5.1 and PowerShell 7. Walking the
        chain is three lines; a `catch [UnauthorizedAccessException]` that missed
        would send the denial down the generic branch and put a red lamp on a
        healthy file server, which is the whole failure this file is about.
    #>
    param($ErrorRecord)
    $e = $ErrorRecord.Exception
    while ($e) {
        if ($e -is [System.UnauthorizedAccessException]) { return $true }
        $e = $e.InnerException
    }
    return $false
}

exit (Invoke-SurfactorCheck {
    if (-not $Path) {
        Write-Warning 'smb: no path given (-Path, or $env:SMB_PATH)'
        return 'unknown'
    }
    if ($Path -notmatch '^\\\\([^\\]+)\\([^\\]+)') {
        Write-Warning "smb: '$Path' is not a UNC path (\\server\share\...)"
        return 'unknown'
    }
    $server = $Matches[1]

    # Step 1: can we even ask? A name that does not resolve is the same case as
    # Check-TcpPort.ps1's HostNotFound — the file server never heard from us, so
    # we have no opinion about it.
    $isLiteralAddress = $false
    $parsed = [System.Net.IPAddress]::Any
    if ([System.Net.IPAddress]::TryParse($server, [ref]$parsed)) { $isLiteralAddress = $true }
    if (-not $isLiteralAddress) {
        try {
            $null = [System.Net.Dns]::GetHostAddresses($server)
        } catch {
            Write-Warning "smb: cannot resolve $server — we never got as far as asking the file server"
            return 'unknown'
        }
    }

    # Step 2: use the share the way a user would.
    try {
        $entries = [System.IO.Directory]::GetFileSystemEntries($Path)
        Write-Host "smb: $Path listed ($($entries.Count) entries)"
    } catch {
        if (Test-SurfactorAccessDenied $_) {
            Write-Warning "smb: ACCESS DENIED on $Path as $env:USERNAME — the server answered, about us, not about itself"
            return 'unknown'
        }
        Write-Warning "smb: $Path did not open ($($_.Exception.Message))"
        return 'down'
    }

    if (-not $CanaryFile) { return 'up' }

    $canaryPath = if ($CanaryFile -match '^([A-Za-z]:|\\\\)') { $CanaryFile } else { Join-Path $Path $CanaryFile }

    if ($Write) {
        $stamp = "surfactor canary $env:COMPUTERNAME $((Get-Date).ToString('o'))"
        try {
            [System.IO.File]::WriteAllText($canaryPath, $stamp)
        } catch {
            if (Test-SurfactorAccessDenied $_) {
                Write-Warning "smb: cannot write $canaryPath as $env:USERNAME — a permission of ours says nothing about the server"
                return 'unknown'
            }
            Write-Warning "smb: write to $canaryPath failed ($($_.Exception.Message))"
            return 'down'
        }
        try {
            $back = [System.IO.File]::ReadAllText($canaryPath)
        } catch {
            Write-Warning "smb: wrote $canaryPath and could not read it back ($($_.Exception.Message))"
            return 'down'
        }
        if ($back -ne $stamp) {
            Write-Warning "smb: $canaryPath read back different from what we wrote"
            return 'down'
        }
        Write-Host "smb: canary written and read back on $Path"
        return 'up'
    }

    try {
        $content = [System.IO.File]::ReadAllText($canaryPath)
    } catch {
        if (Test-SurfactorAccessDenied $_) {
            Write-Warning "smb: ACCESS DENIED reading $canaryPath as $env:USERNAME — grant the task account (SYSTEM = the machine account) read on it"
            return 'unknown'
        }
        # The share listed and the file we were told to read is not readable.
        # Naming a canary is what extends this node's claim to cover it.
        Write-Warning "smb: canary $canaryPath is missing or unreadable ($($_.Exception.Message))"
        return 'down'
    }

    Write-Host "smb: canary $canaryPath read ($($content.Length) chars)"
    return 'up'
})
