<#
.SYNOPSIS
    "How long until this certificate takes the service down?" — the Windows half
    of ../bash/tls-expiry.sh.

.DESCRIPTION
    The one check in this directory whose whole purpose is to go AMBER.
    Certificate expiry is the rare infrastructure failure you can see coming to
    the day, and a node that can only be green or red gives you the news on the
    morning it is already an outage. This one gives you a fortnight.

        Demo-seed node: give it its own — see below
        Schedule:       every 15 min        expect_every: 2700

    What it can conclude

        up        more than -WarnDays (default 14) left.
        degraded  inside the warning window. Nothing is broken yet and something
                  will be. This state is ASSERTED here, by this reporter, from a
                  threshold this reporter owns — surfactor holds no thresholds
                  and would never derive amber from anything (ADR 0009). Change
                  the number and you have changed what amber means, which is the
                  right place for that decision to live.
        down      NotAfter is in the past. Every client is being warned off right
                  now, and this has been avoidable for a fortnight.
        down      NotBefore is in the future — a certificate installed early, or
                  a clock that is wrong somewhere. Clients reject it either way.
        unknown   we could not get a certificate to look at: the name will not
                  resolve, nothing is listening, the handshake failed. NO
                  CERTIFICATE IN HAND MEANS NO OPINION ABOUT ITS EXPIRY. The
                  endpoint may well be down — that is the port check's and
                  Check-TlsHandshake.ps1's job to say, not this one's, and
                  saying it here would put one outage on two lamps with one of
                  them lying about why.

    Why the timing is not obvious

        Fourteen days is a default, not a recommendation. Set it from how long a
        renewal actually takes YOU, worst case, including the change window:
        7 days where ACME renews automatically; 30 where a purchase order is in
        the way; however long a person's leave is where an internal CA is signed
        by hand. Ninety days out is not a warning, it is noise, and a node that
        is amber for three months is a node people stop looking at.

    What it CANNOT conclude

        Anything about the certificate the NEXT client will see. Behind a load
        balancer we get one member per run, and a pool where one member was
        missed on renewal day reports green from the others.

        Anything about the intermediates. An intermediate that expires before
        the leaf breaks the chain exactly as an expired leaf does, and this
        reads the leaf only. Check-TlsHandshake.ps1, which validates the whole
        chain, catches that — on the day, and not before. Run both.

        Whether the certificate is the RIGHT one: a perfectly fresh certificate
        for the wrong name is green here.

        That renewal has HAPPENED, only that expiry is not near. A service still
        serving the old certificate after a renewal looks identical to one
        nobody has renewed, until the day it does not.

    Give it its own node

        Do not point this at the node Check-TlsHandshake.ps1 reports to. Two
        reporters on one node fight, the last PATCH wins, and surfactor marks it
        contested (../CONTRACT.md §One node, one reporter). They are also two
        different claims — "TLS works" and "TLS will still work in a fortnight"
        — and only the second one can be acted on with time to spare.

    Validation is deliberately NOT performed here: reading NotAfter needs no
    trust decision, so this reads the expiry of a self-signed certificate quite
    happily and tells you the truth about it. Whether the chain is trusted is
    Check-TlsHandshake.ps1's question, and mixing them would make one lamp mean
    two things.

.EXAMPLE
    $env:SURFACTOR_URL = 'http://surfactor.internal:9090'
    $env:SURFACTOR_NODE = '190'
    .\Check-TlsExpiry.ps1 -TargetHost portal.corp.example -WarnDays 30

.EXAMPLE
    schtasks /Create /SC MINUTE /MO 15 /TN "surfactor portal cert" /TR `
      "powershell -NoProfile -ExecutionPolicy Bypass -File C:\ops\surfactor\Check-TlsExpiry.ps1 -TargetHost portal.corp.example"
#>

[CmdletBinding()]
param(
    [Parameter(Mandatory = $true)][string]$TargetHost,
    [int]$Port = 443,
    [string]$ServerName,
    # At or under this many days left: degraded.
    [int]$WarnDays = 14,
    [int]$TimeoutSeconds = 10
)

. "$PSScriptRoot\Report-Surfactor.ps1"

exit (Invoke-SurfactorCheck {
    $sni = if ($ServerName) { $ServerName } else { $TargetHost }

    try {
        $addrs = [System.Net.Dns]::GetHostAddresses($TargetHost)
        if (-not $addrs -or $addrs.Count -eq 0) { throw 'no addresses' }
    } catch {
        Write-Warning "cannot resolve $TargetHost — no certificate to read"
        return 'unknown'
    }

    $client = New-Object System.Net.Sockets.TcpClient
    $stream = $null
    $cert = $null
    try {
        $async = $client.BeginConnect($TargetHost, $Port, $null, $null)
        if (-not $async.AsyncWaitHandle.WaitOne([TimeSpan]::FromSeconds($TimeoutSeconds))) {
            Write-Warning "no certificate obtained from ${TargetHost}:$Port (no answer) — no opinion about its expiry"
            return 'unknown'
        }
        $client.EndConnect($async)

        # Accept ANY certificate for the handshake. That is not laxness, it is
        # the point: an expired or untrusted certificate still HAS a NotAfter,
        # and refusing to look at it would report `unknown` for exactly the
        # certificate this node exists to warn about.
        $cb = [System.Net.Security.RemoteCertificateValidationCallback] { return $true }
        $stream = New-Object System.Net.Security.SslStream($client.GetStream(), $false, $cb)
        $stream.ReadTimeout = $TimeoutSeconds * 1000
        $stream.WriteTimeout = $TimeoutSeconds * 1000
        $stream.AuthenticateAsClient($sni)
        $cert = New-Object System.Security.Cryptography.X509Certificates.X509Certificate2(
                    $stream.RemoteCertificate)
    } catch {
        # Down, filtered, no TLS on the port, no protocol in common — all of
        # those belong to another node. Ours has nothing to say.
        Write-Warning "no certificate obtained from ${TargetHost}:$Port ($($_.Exception.Message)) — no opinion about its expiry"
        return 'unknown'
    } finally {
        if ($stream) { $stream.Dispose() }
        $client.Close()
    }

    if (-not $cert) {
        Write-Warning "the handshake produced no certificate to read"
        return 'unknown'
    }

    $now = [DateTime]::UtcNow
    $notAfter = $cert.NotAfter.ToUniversalTime()
    $notBefore = $cert.NotBefore.ToUniversalTime()

    if ($notBefore -gt $now) {
        Write-Warning "NOT YET VALID — NotBefore is $($notBefore.ToString('u')). Clients reject it now."
        return 'down'
    }
    if ($notAfter -le $now) {
        Write-Warning "EXPIRED on $($notAfter.ToString('u')) — $($cert.Subject)"
        return 'down'
    }

    $days = [int][Math]::Floor(($notAfter - $now).TotalDays)
    if ($days -le $WarnDays) {
        Write-Warning "${days}d left (NotAfter $($notAfter.ToString('u'))), threshold ${WarnDays}d — $($cert.Subject)"
        return 'degraded'   # asserted here, from a threshold this file owns
    }
    Write-Host "${days}d left (NotAfter $($notAfter.ToString('u'))) — $($cert.Subject)"
    return 'up'
})
