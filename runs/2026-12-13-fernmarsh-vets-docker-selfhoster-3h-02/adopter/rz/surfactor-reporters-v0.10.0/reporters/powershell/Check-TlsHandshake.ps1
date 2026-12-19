<#
.SYNOPSIS
    "Does TLS actually complete, and does the chain verify?" — the Windows half
    of ../bash/tls-handshake.sh, on SslStream.

.DESCRIPTION
    Not "is 443 accepting". reporters/lab has the row that proves the
    difference: `break cert` leaves "TCP 443 accepting" green and turns this one
    red, from the same second on the same socket. The port is fine. It is the
    certificate that expired, and every browser on the estate is showing an
    interstitial.

        Demo-seed node: "TLS handshake completes"
        Schedule:       every 60 s          expect_every: 180

    What it can conclude

        up        a full handshake completed AND the chain validated, with the
                  name matching. A client would have connected with no warning.
        down      the handshake failed, or completed and validation failed —
                  expired, self-signed, unknown issuer, name mismatch, a chain
                  missing its intermediate, no protocol or cipher in common.
                  Every one of those is the service refusing to be used.
        down      nothing is listening: refused, reset or silent. We asked, and
                  the answer was no.
        unknown   the name will not resolve, this host has no route out, or the
                  -CaThumbprint we were told to require is not something we can
                  check against.

    What it CANNOT conclude

        Anything about a certificate that is merely getting old. Expiry is a
        separate node with a separate reporter — Check-TlsExpiry.ps1 — because
        expiry is the one TLS fault you can see coming, and a node that can only
        be green or red cannot warn you. Run both against the same endpoint:
        this one is the outage, that one is the fortnight of notice.

        That the SERVICE behind the TLS works. A perfect handshake in front of a
        502 is green here and useless to a user; that is a content check and
        wants its own stop.

        Which certificate a load balancer shows the NEXT client — we see one
        member per run.

        Anything about client certificates or mutual TLS, which this does not
        present.

    Validation is the Windows CA store's, which on a domain member includes
    your internal roots by Group Policy — so an internal PKI usually needs no
    configuration here at all. That is the one respect in which the Windows
    reporter has an easier job than the bash one, which has to be handed a CA
    file. -CaThumbprint pins the expected root on top of that, for the case
    where "some trusted CA" is not good enough.

.EXAMPLE
    $env:SURFACTOR_URL = 'http://surfactor.internal:9090'
    $env:SURFACTOR_NODE = '137'
    .\Check-TlsHandshake.ps1 -TargetHost portal.corp.example

.EXAMPLE
    schtasks /Create /SC MINUTE /MO 1 /TN "surfactor portal TLS" /TR `
      "powershell -NoProfile -ExecutionPolicy Bypass -File C:\ops\surfactor\Check-TlsHandshake.ps1 -TargetHost portal.corp.example"
#>

[CmdletBinding()]
param(
    # Not "Host": $Host is an automatic variable in PowerShell and binding over
    # it is one of the quieter ways to break a script on someone else's box.
    [Parameter(Mandatory = $true)][string]$TargetHost,
    [int]$Port = 443,
    # SNI, if it differs from the connect host (a load balancer member address).
    [string]$ServerName,
    # Optional: require this root/issuer thumbprint in the validated chain, on
    # top of the store's own verdict.
    [string]$CaThumbprint,
    [int]$TimeoutSeconds = 10
)

. "$PSScriptRoot\Report-Surfactor.ps1"

exit (Invoke-SurfactorCheck {
    $sni = if ($ServerName) { $ServerName } else { $TargetHost }

    # RESOLVE FIRST, as its own explicit step. A name we never resolved is a
    # question we never asked, and must never be `down` — the same lesson the
    # bash reporters carry, and the one reporters/lab caught in the wild.
    try {
        $addrs = [System.Net.Dns]::GetHostAddresses($TargetHost)
        if (-not $addrs -or $addrs.Count -eq 0) { throw 'no addresses' }
    } catch {
        Write-Warning "cannot resolve $TargetHost — we never reached the service"
        return 'unknown'
    }

    $client = New-Object System.Net.Sockets.TcpClient
    $stream = $null
    try {
        $async = $client.BeginConnect($TargetHost, $Port, $null, $null)
        if (-not $async.AsyncWaitHandle.WaitOne([TimeSpan]::FromSeconds($TimeoutSeconds))) {
            Write-Warning "no answer from ${TargetHost}:$Port within ${TimeoutSeconds}s"
            return 'down'       # we asked; nothing answered
        }
        $client.EndConnect($async)
    } catch [System.Net.Sockets.SocketException] {
        switch ($_.Exception.SocketErrorCode) {
            ([System.Net.Sockets.SocketError]::NetworkUnreachable) {
                Write-Warning "no route from this host to $TargetHost — the packet never left"
                return 'unknown'
            }
            ([System.Net.Sockets.SocketError]::HostUnreachable) {
                Write-Warning "no route from this host to $TargetHost — the packet never left"
                return 'unknown'
            }
            default {
                Write-Warning "nothing accepted a connection on ${TargetHost}:$Port ($($_.Exception.SocketErrorCode))"
                return 'down'
            }
        }
    }

    try {
        # The validation callback records WHY, and returns the store's own
        # verdict unchanged. Never `return $true` here: a callback that always
        # accepts turns this reporter into the port check it exists to be
        # better than, and does it silently.
        $script:tlsErrors = $null
        $script:tlsChain = $null
        $cb = [System.Net.Security.RemoteCertificateValidationCallback] {
            param($sender, $certificate, $chain, $sslPolicyErrors)
            $script:tlsErrors = $sslPolicyErrors
            $script:tlsChain = $chain
            return ($sslPolicyErrors -eq [System.Net.Security.SslPolicyErrors]::None)
        }
        $stream = New-Object System.Net.Security.SslStream($client.GetStream(), $false, $cb)
        $stream.ReadTimeout = $TimeoutSeconds * 1000
        $stream.WriteTimeout = $TimeoutSeconds * 1000
        # AuthenticateAsClient with the SNI name is what makes this a real
        # handshake and not a socket test: name mismatch, expiry and an
        # untrusted issuer all surface here.
        $stream.AuthenticateAsClient($sni)
    } catch [System.Security.Authentication.AuthenticationException] {
        $why = if ($null -ne $script:tlsErrors) { "$script:tlsErrors" } else { $_.Exception.Message }
        Write-Warning "TLS validation failed for ${TargetHost}:$Port as '$sni' — $why"
        return 'down'           # it presented a chain and the chain is not good
    } catch [System.IO.IOException] {
        Write-Warning "the handshake failed against ${TargetHost}:$Port — $($_.Exception.Message)"
        return 'down'           # it answered, and would not complete TLS
    } finally {
        if ($stream) { $stream.Dispose() }
        $client.Close()
    }

    if ($CaThumbprint) {
        $wanted = $CaThumbprint -replace '[^0-9A-Fa-f]', ''
        $found = $false
        if ($script:tlsChain) {
            foreach ($e in $script:tlsChain.ChainElements) {
                if ($e.Certificate.Thumbprint -and
                    ($e.Certificate.Thumbprint -replace '[^0-9A-Fa-f]', '') -ieq $wanted) {
                    $found = $true
                }
            }
        } else {
            Write-Warning 'the handshake gave us no chain to check -CaThumbprint against'
            return 'unknown'    # we were told to check something we cannot see
        }
        if (-not $found) {
            Write-Warning "the chain validated but does not contain the required issuer $CaThumbprint"
            return 'down'
        }
    }

    Write-Host "verified handshake with ${TargetHost}:$Port as '$sni'"
    return 'up'
})
