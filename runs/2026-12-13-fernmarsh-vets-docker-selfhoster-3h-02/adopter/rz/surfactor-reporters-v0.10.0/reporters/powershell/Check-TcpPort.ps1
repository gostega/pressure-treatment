<#
.SYNOPSIS
    "Is this TCP port accepting connections?" — the smallest complete surfactor
    reporter for Windows.

.DESCRIPTION
    The pattern every other reporter in reporters/ follows: a check script block that
    reaches a verdict, and Report-Surfactor.ps1 to turn that verdict into a
    state.

        Demo-seed node: "TCP 587 accepting" (Email Flow, stop 5)
        Schedule:       every 60 s          expect_every: 180

    The distinction this file exists to show: a refused or unanswered connection
    is 'down' (we asked, and the answer was no); being unable to ASK — a name
    that does not resolve, no route off this box — is 'unknown', because the
    thing we were sent to check never heard from us. Reporting 'down' because
    our own probe was broken is the one thing surfactor's promise cannot
    survive.

    Deliberately uses TcpClient rather than Test-NetConnection: the latter is
    absent on Server Core installs and slow enough to trip a one-minute
    schedule, and this reporter has to run on the boxes nobody will install
    anything on.

.EXAMPLE
    $env:SURFACTOR_URL = 'http://surfactor.internal:9090'
    $env:SURFACTOR_NODE = '17'
    .\Check-TcpPort.ps1 -TargetHost mail01 -Port 587

.EXAMPLE
    Register it, reading the token from the task account's environment and never
    from the command line:

    schtasks /Create /SC MINUTE /MO 1 /TN "surfactor mail01:587" /TR `
      "powershell -NoProfile -ExecutionPolicy Bypass -File C:\ops\surfactor\Check-TcpPort.ps1 -TargetHost mail01 -Port 587"
#>

[CmdletBinding()]
param(
    # Not "Host": $Host is an automatic variable in PowerShell and binding over
    # it is one of the quieter ways to break a script on someone else's box.
    [Parameter(Mandatory = $true)][string]$TargetHost,
    [Parameter(Mandatory = $true)][int]$Port,
    [int]$ConnectTimeoutSeconds = 5
)

. "$PSScriptRoot\Report-Surfactor.ps1"

exit (Invoke-SurfactorCheck {
    $client = New-Object System.Net.Sockets.TcpClient
    try {
        $async = $client.BeginConnect($TargetHost, $Port, $null, $null)
        if (-not $async.AsyncWaitHandle.WaitOne([TimeSpan]::FromSeconds($ConnectTimeoutSeconds))) {
            'down'                      # we asked; nothing answered in time
        } else {
            $client.EndConnect($async)  # throws on refusal — caught below
            'up'
        }
    } catch [System.Net.Sockets.SocketException] {
        # Refusal and reset are answers: down. A name that will not resolve is
        # not an answer at all: unknown.
        if ($_.Exception.SocketErrorCode -eq [System.Net.Sockets.SocketError]::HostNotFound) {
            Write-Warning "cannot resolve $TargetHost"
            'unknown'
        } else {
            'down'
        }
    } finally {
        $client.Close()
    }
})
