<#
.SYNOPSIS
    "Will the firewall let this host out on this port?" — the Windows half of
    ../bash/egress-port.sh.

.DESCRIPTION
    The question a mail relay asks about 25/tcp, a till asks about 443 to the
    acquirer, and a backup agent asks about whatever its offsite target listens
    on. It is not the same question as "is that service up" — the answer you
    want is about the path OUT, and the difference shows the morning a firewall
    change lands: fourteen services are healthy, and this host cannot reach any
    of them.

        Demo-seed node: "Egress firewall permits 25/tcp",
                        "Egress firewall permits 443 to acquirer"
        Schedule:       every 5 min         expect_every: 900

    What it can conclude

        up        the connection established. Packets left this host, crossed
                  the firewall, reached the target and came back.
        down      the SYN went out and nothing came back within the timeout. A
                  silently dropped SYN is the signature of a DROP rule, and it
                  is what an application experiences as a hang. See the warning.
        unknown   the connection was REFUSED or RESET. A reset proves packets
                  crossed in both directions — so egress works — but a reset is
                  also what a REJECT rule sends, and from here the two are
                  identical. Neither "blocks" nor "permits" can be asserted, so
                  nothing is. Say which you mean with -OnRefused.
        unknown   the name will not resolve, or this host has no route out.

    The warning, in full, because a red lamp here is expensive

        A DEAD TARGET IS SILENT IN EXACTLY THE WAY A DROP RULE IS SILENT. If the
        host you connect to is switched off, this reporter says the firewall is
        blocking you — a false statement about the firewall, on the node the
        firewall owns. There is no way to tell those apart from one endpoint,
        and the defence is entirely in the choice of target:

          * Pick something ALWAYS listening and not yours to break — a cloud
            provider's regional endpoint, your DR site's load balancer, the
            ISP's relay. Not a colleague's VM, and not a box in the same rack as
            the thing you are testing egress FOR.
          * Prefer a target whose own outage would be newsworthy, so you find
            out from somewhere other than this lamp.
          * Write the target into the node's description. Whoever sees this red
            at 03:00 needs to know what was being connected to before they touch
            the firewall.

        `unknown` on a refusal is the conservative half of the same argument,
        and it is why this file is not Check-TcpPort.ps1 with a different name.
        That one is about the SERVICE, where a refusal is the service saying no.
        This one is about the PATH, where a refusal proves the path works.

    -OnRefused is that judgement made explicit, per node, in advance

        unknown  (default) we cannot tell a REJECT rule from a stopped listener.
        down     "my target is always listening, so a reset is my firewall
                 rejecting me." True on a well-chosen target, a lie on a badly
                 chosen one.
        up       "a reset proves my packets crossed, which is all this node
                 claims." True — and it leaves the node green while the service
                 behind it is off, which is fine if the node really is about the
                 path and a trap if anyone reads it as being about the service.

    What it CANNOT conclude

        Anything about a different destination on the same port: egress policy
        is per destination, often per user or per application, and a green lamp
        for 443 to one host says nothing about 443 to another.

        Anything about what a PROXY did. Where egress is through an explicit or
        transparent proxy this connects to the proxy, and a policy denial
        arrives as an application-layer error inside a perfectly good TCP
        connection — which reads as `up` here.

        That the PAYLOAD gets through. A firewall that permits the handshake and
        then drops on inspection (DPI, TLS inspection, an SMTP proxy rejecting
        DATA) is invisible to a check that only connects. Check the protocol
        instead where that is the risk.

    Uses TcpClient rather than Test-NetConnection deliberately: the latter is
    absent on Server Core and slow enough to trip a five-minute schedule, and
    this reporter has to run on the boxes nobody will install anything on.

.EXAMPLE
    $env:SURFACTOR_URL = 'http://surfactor.internal:9090'
    $env:SURFACTOR_NODE = '132'
    .\Check-EgressPort.ps1 -TargetHost aspmx.l.google.com -Port 25

.EXAMPLE
    schtasks /Create /SC MINUTE /MO 5 /TN "surfactor egress 25" /TR `
      "powershell -NoProfile -ExecutionPolicy Bypass -File C:\ops\surfactor\Check-EgressPort.ps1 -TargetHost aspmx.l.google.com -Port 25"
#>

[CmdletBinding()]
param(
    [Parameter(Mandatory = $true)][string]$TargetHost,
    [Parameter(Mandatory = $true)][int]$Port,
    # What a refusal or reset means for THIS node. Set it deliberately.
    [ValidateSet('unknown', 'up', 'down')][string]$OnRefused = 'unknown',
    [int]$TimeoutSeconds = 8
)

. "$PSScriptRoot\Report-Surfactor.ps1"

exit (Invoke-SurfactorCheck {
    # RESOLVE FIRST, as its own explicit step: a name we never resolved is a
    # question we never asked, and must never be `down`.
    try {
        $addrs = [System.Net.Dns]::GetHostAddresses($TargetHost)
        if (-not $addrs -or $addrs.Count -eq 0) { throw 'no addresses' }
    } catch {
        Write-Warning "cannot resolve $TargetHost — we never tried to leave"
        return 'unknown'
    }

    $client = New-Object System.Net.Sockets.TcpClient
    try {
        $async = $client.BeginConnect($TargetHost, $Port, $null, $null)
        if (-not $async.AsyncWaitHandle.WaitOne([TimeSpan]::FromSeconds($TimeoutSeconds))) {
            Write-Warning "nothing came back from ${TargetHost}:$Port in ${TimeoutSeconds}s — a silently dropped SYN is what a DROP rule looks like"
            return 'down'
        }
        $client.EndConnect($async)
        Write-Host "connected to ${TargetHost}:$Port — egress on $Port/tcp works from this host"
        return 'up'
    } catch [System.Net.Sockets.SocketException] {
        switch ($_.Exception.SocketErrorCode) {
            ([System.Net.Sockets.SocketError]::ConnectionRefused) {
                Write-Warning "${TargetHost}:$Port RESET the connection — packets crossed, but a REJECT rule and a stopped listener look identical (-OnRefused $OnRefused)"
                return $OnRefused
            }
            ([System.Net.Sockets.SocketError]::ConnectionReset) {
                Write-Warning "${TargetHost}:$Port RESET the connection — packets crossed, but a REJECT rule and a stopped listener look identical (-OnRefused $OnRefused)"
                return $OnRefused
            }
            ([System.Net.Sockets.SocketError]::NetworkUnreachable) {
                Write-Warning "no route from this host to $TargetHost — the packet never left (our routing, not the firewall)"
                return 'unknown'
            }
            ([System.Net.Sockets.SocketError]::HostUnreachable) {
                Write-Warning "no route from this host to $TargetHost — the packet never left (our routing, not the firewall)"
                return 'unknown'
            }
            ([System.Net.Sockets.SocketError]::TimedOut) {
                Write-Warning "nothing came back from ${TargetHost}:$Port — a silently dropped SYN is what a DROP rule looks like"
                return 'down'
            }
            default {
                Write-Warning "no verdict for ${TargetHost}:$Port ($($_.Exception.SocketErrorCode))"
                return 'unknown'
            }
        }
    } finally {
        $client.Close()
    }
})
