<#
.SYNOPSIS
    "Is this page actually serving the right thing?" — from Windows.

.DESCRIPTION
    The Windows half of reporters/bash/http-content.sh. Not "does it answer
    200": a web application whose database has gone, whose session store is
    empty or whose deployment half-finished will very often return a cheerful
    200 containing an error page, a login form nobody asked for, or the default
    IIS welcome. Every status-code monitor calls that healthy. This checks the
    status code AND a string that is only there when the thing really works.

        Demo-seed node: "nginx serving" (Webmail UI, stop 4)
        Schedule:       every 60 s          expect_every: 180

    ── Choose the string carefully; it is half the check ───────────────────

    The string is the claim. Pick something only present when the application
    has done its work — a value rendered from the database, a build identifier,
    the title of a page that needs a working session store. A string from the
    static template will still be there while everything behind it is on fire,
    and then this is an expensive status-code check.

    ── What it can conclude ────────────────────────────────────────────────

        up        the expected status, and the expected string in the body.
        degraded  the expected status, and the string is NOT there. Up,
                  serving, and serving the wrong thing — the case this file
                  exists for, and the reason amber is a state.
        down      5xx, a status other than the one expected, an empty reply, or
                  a certificate that will not verify. All of those are the
                  server answering, and answering wrongly.
        unknown   the name will not resolve, the connection was refused or
                  never established, or the request timed out. No answer, so no
                  opinion.

    ── The two boundaries worth stating ────────────────────────────────────

    A REFUSED CONNECTION IS 'unknown', AN EMPTY REPLY IS 'down'. A refusal
    exercised nothing of the web server (and it is the TCP-port node's
    question); an empty reply means it accepted the request and then failed to
    answer it, which is the web server failing at its job.

    A CERTIFICATE THAT WILL NOT VERIFY IS 'down'. A browser would show a wall
    instead of the page, so the service is unusable. It does mean the lamp goes
    red if the MACHINE'S trust store rots, so on an internal PKI make sure the
    CA is installed rather than reaching for -SkipCertificateCheck.

    ── Environment ─────────────────────────────────────────────────────────

        HTTP_BASIC_USER      optional   HTTP basic auth user
        HTTP_BASIC_PASSWORD  optional   its password — environment, never argv

    A password in argv is in the Task Scheduler XML and in the command line of
    a process anyone can list (CONTRACT.md §Secrets).

.EXAMPLE
    $env:SURFACTOR_URL  = 'http://surfactor.internal:9090'
    $env:SURFACTOR_NODE = '31'
    .\Check-HttpContent.ps1 -Url https://webmail.corp.example/login -ExpectString 'Sign in to Webmail'

.EXAMPLE
    schtasks /Create /SC MINUTE /MO 1 /TN "surfactor webmail" /TR `
      "powershell -NoProfile -ExecutionPolicy Bypass -File C:\ops\surfactor\Check-HttpContent.ps1 -Url https://webmail.corp.example/login -ExpectString 'Sign in to Webmail'"
#>

[CmdletBinding()]
param(
    [Parameter(Mandatory = $true)][string]$Url,
    [Parameter(Mandatory = $true)][string]$ExpectString,
    [int]$ExpectStatus = 200,
    [int]$TimeoutSeconds = 10,
    # Say why in the node's description if you use this.
    [switch]$SkipCertificateCheck
)

. "$PSScriptRoot\Report-Surfactor.ps1"

exit (Invoke-SurfactorCheck {
    # Windows PowerShell 5.1 negotiates SSL3/TLS1.0 by default and then fails
    # against anything modern with an error that reads like an outage. Ask for
    # TLS 1.2 explicitly; PowerShell 7 already does the right thing.
    try {
        [System.Net.ServicePointManager]::SecurityProtocol =
            [System.Net.SecurityProtocolType]::Tls12 -bor [System.Net.ServicePointManager]::SecurityProtocol
    } catch { }

    $params = @{
        Uri             = $Url
        TimeoutSec      = $TimeoutSeconds
        UseBasicParsing = $true          # no IE engine; absent on Server Core
        ErrorAction     = 'Stop'
        Method          = 'Get'
    }
    if ($env:HTTP_BASIC_USER) {
        $secure = ConvertTo-SecureString $env:HTTP_BASIC_PASSWORD -AsPlainText -Force
        $params['Credential'] = New-Object System.Management.Automation.PSCredential(
            $env:HTTP_BASIC_USER, $secure)
    }
    if ($SkipCertificateCheck -and $PSVersionTable.PSVersion.Major -ge 6) {
        $params['SkipCertificateCheck'] = $true
    }

    try {
        $response = Invoke-WebRequest @params
        $status = [int]$response.StatusCode
        $body = [string]$response.Content
    } catch [System.Net.WebException] {
        # Invoke-WebRequest throws on a non-2xx, so a real HTTP answer arrives
        # here as an exception with a response attached. That response is a
        # verdict; the absence of one is not.
        $webResponse = $_.Exception.Response
        if ($webResponse) {
            $status = [int]$webResponse.StatusCode
            $body = ''
        } else {
            switch ($_.Exception.Status) {
                'NameResolutionFailure' {
                    Write-Warning "cannot resolve the host in $Url"
                    return 'unknown'    # we never found the server
                }
                'ConnectFailure' {
                    Write-Warning "connection refused or unreachable — that is the TCP node's question, not this one"
                    return 'unknown'
                }
                'Timeout' {
                    Write-Warning "no complete answer within ${TimeoutSeconds}s"
                    return 'unknown'
                }
                'TrustFailure' {
                    Write-Warning "the certificate for $Url will not verify — a browser would refuse it too"
                    return 'down'       # it answered, with something unusable
                }
                'SecureChannelFailure' {
                    Write-Warning "TLS would not negotiate with $Url"
                    return 'down'
                }
                'ReceiveFailure' {
                    Write-Warning "empty reply — it accepted the request and answered nothing"
                    return 'down'       # the web server failing at its job
                }
                default {
                    Write-Warning "request failed: $($_.Exception.Status) — $($_.Exception.Message)"
                    return 'unknown'    # an error we cannot attribute is not a verdict
                }
            }
        }
    } catch {
        # PowerShell 7 raises HttpRequestException rather than WebException for
        # the transport failures above. None of them exercised the application,
        # so the safe half is the right half.
        if ($_.Exception.Response) {
            $status = [int]$_.Exception.Response.StatusCode
            $body = ''
        } else {
            Write-Warning "request failed: $($_.Exception.Message)"
            return 'unknown'
        }
    }

    if ($status -ne $ExpectStatus) {
        Write-Warning "$Url answered $status, expected $ExpectStatus"
        return 'down'                   # it answered, and the answer was wrong
    }

    if ($body -like "*$ExpectString*") {
        Write-Host "http-content: $Url answered $status and contains the expected content"
        return 'up'
    }

    # The body is NOT printed: an error page routinely carries a session id or
    # an internal host name, and this output ends up in the task's history and
    # in whatever collects it. Its length is enough to tell a blank page from a
    # wrong one.
    Write-Warning "$Url answered $status but the body ($($body.Length) chars) does not contain the expected content"
    return 'degraded'                   # up, serving, serving the wrong thing
})
