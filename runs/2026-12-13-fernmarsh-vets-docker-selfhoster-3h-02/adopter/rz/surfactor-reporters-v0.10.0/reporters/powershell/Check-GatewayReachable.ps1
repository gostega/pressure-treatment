<#
.SYNOPSIS
    "Can this host reach its next hop?" — the Windows half of
    ../bash/gateway-reachable.sh.

.DESCRIPTION
    The stop every other stop sits behind. A workstation whose default gateway
    has gone is a workstation for which every remote service is down, and none
    of those services has anything wrong with it — so this node is what stops a
    board painting fifteen healthy servers red for one dead router.

        Demo-seed node: "Core router reachable"
        Schedule:       every 60 s          expect_every: 180

    What it can conclude

        up        the gateway answered: an ICMP echo reply, or (with -Port) a
                  TCP connection, or a TCP RESET. A reset is an answer — the
                  gateway's own stack built and sent that packet, which is proof
                  it is alive and routing to us.
        down      the gateway is silent: no echo reply, and no answer on the TCP
                  port if one was given. Our packets left and nothing came back.
        unknown   this host has NO ROUTE to send on — no default gateway in the
                  table, or the stack answered "network unreachable" before a
                  packet ever left. That is a fault in THIS host's networking,
                  not evidence about the router.

    The distinction, and why it costs a whole branch

        reporters/lab caught two shipped TCP reporters disagreeing about
        EHOSTUNREACH — one said `down`, one said `unknown` — from the same
        container in the same second. For a service on another network that is
        arguable. For the next hop it is not, and this file takes the strict
        side: "network unreachable" from our own stack means the packet was
        never transmitted. The NIC is down, or has no address, or the routing
        table is empty. We learned nothing about the router, and a red lamp on
        the ROUTER node would be blaming someone else's equipment for our own
        dead adapter.

        A dropped packet is different: it was sent, and nothing came back. That
        is the router failing to do the one thing the node claims it does.

    What it CANNOT conclude, and the one way to make it lie

        Some gateways do not answer ICMP. A router with echo replies disabled,
        or rate-limiting them under load, is silent to this check while
        forwarding perfectly — and this reporter would call that `down` for
        ever. That is the one false positive it can produce, and the defence is
        procedural: set -Port to something the gateway itself listens on (443
        for its management page, 22, 179 for a BGP speaker) so the check has a
        second way to ask, and confirm the FIRST run says `up` before you trust
        the node. A check nobody has seen green is a check nobody has verified.

        It proves nothing beyond the first hop — not that the router forwards,
        not that its uplink is alive, not that NAT works. Those are their own
        stops. And nothing about a redundant pair: "one of the two is dead" is
        invisible from a client using the other one, so an HA pair wants two
        nodes.

    Deliberately does not use Test-NetConnection: it is absent on Server Core
    installs, and its own -InformationLevel Detailed pass is slow enough to trip
    a one-minute schedule. Ping and TcpClient are everywhere.

.EXAMPLE
    $env:SURFACTOR_URL = 'http://surfactor.internal:9090'
    $env:SURFACTOR_NODE = '131'
    .\Check-GatewayReachable.ps1 -Gateway 10.0.0.1 -Port 443

.EXAMPLE
    schtasks /Create /SC MINUTE /MO 1 /TN "surfactor core router" /TR `
      "powershell -NoProfile -ExecutionPolicy Bypass -File C:\ops\surfactor\Check-GatewayReachable.ps1 -Gateway 10.0.0.1 -Port 443"
#>

[CmdletBinding()]
param(
    # Omit to read this host's default gateway from the routing table, which is
    # what you want on a laptop and NOT what you want on a server whose node
    # names one router — name it there, so the node keeps meaning the same
    # machine after a DHCP change.
    [string]$Gateway,
    # A TCP port on the gateway, tried when ICMP is silent. Strongly recommended.
    [int]$Port = 0,
    [int]$Count = 3,
    [int]$TimeoutSeconds = 5
)

. "$PSScriptRoot\Report-Surfactor.ps1"

function Get-DefaultGateway {
    # Get-NetRoute first (Server 2012+), then the WMI class that is on
    # everything back to Server 2008, then route.exe as the last resort.
    try {
        $r = Get-NetRoute -DestinationPrefix '0.0.0.0/0' -ErrorAction Stop |
             Sort-Object -Property RouteMetric |
             Select-Object -First 1 -ExpandProperty NextHop
        if ($r -and $r -ne '0.0.0.0') { return $r }
    } catch { }
    try {
        $c = Get-CimInstance -ClassName Win32_NetworkAdapterConfiguration `
                -Filter 'IPEnabled = True' -ErrorAction Stop |
             Where-Object { $_.DefaultIPGateway } |
             Select-Object -First 1
        if ($c) { return ($c.DefaultIPGateway | Select-Object -First 1) }
    } catch { }
    return $null
}

exit (Invoke-SurfactorCheck {
    $gw = $Gateway
    if (-not $gw) {
        $gw = Get-DefaultGateway
        if (-not $gw) {
            # No default route at all. A statement about this host, and about
            # nothing else.
            Write-Warning 'this host has no default gateway in its routing table'
            return 'unknown'
        }
        Write-Warning "no -Gateway given; using this host's default route via $gw"
    }

    # ── ICMP ────────────────────────────────────────────────────────────────
    $ping = New-Object System.Net.NetworkInformation.Ping
    $lastStatus = $null
    for ($i = 0; $i -lt $Count; $i++) {
        try {
            $reply = $ping.Send($gw, $TimeoutSeconds * 1000)
        } catch {
            # Send() throws when the address cannot even be formed into a
            # packet — a malformed address, or no network stack to send on.
            Write-Warning "cannot send ICMP to ${gw}: $($_.Exception.Message)"
            return 'unknown'
        }
        $lastStatus = $reply.Status
        if ($reply.Status -eq [System.Net.NetworkInformation.IPStatus]::Success) {
            Write-Host "$gw replies to ICMP in $($reply.RoundtripTime)ms"
            return 'up'
        }
        # These say our own stack would not transmit. The packet never left, so
        # we learned nothing about the router.
        if ($reply.Status -in @([System.Net.NetworkInformation.IPStatus]::BadRoute,
                                [System.Net.NetworkInformation.IPStatus]::DestinationNetworkUnreachable,
                                [System.Net.NetworkInformation.IPStatus]::DestinationHostUnreachable,
                                [System.Net.NetworkInformation.IPStatus]::NoResources)) {
            Write-Warning "no route from this host to ${gw} ($($reply.Status)) — the packet never left (our adapter or our routing table, not the router)"
            return 'unknown'
        }
    }

    # ── TCP, when ICMP was silent ───────────────────────────────────────────
    if ($Port -le 0) {
        Write-Warning "$gw did not answer $Count echo requests ($lastStatus); if this gateway does not answer ICMP at all, pass -Port — see the header"
        return 'down'       # we asked, and nothing came back
    }

    $client = New-Object System.Net.Sockets.TcpClient
    try {
        $async = $client.BeginConnect($gw, $Port, $null, $null)
        if (-not $async.AsyncWaitHandle.WaitOne([TimeSpan]::FromSeconds($TimeoutSeconds))) {
            Write-Warning "$gw answered neither ICMP nor TCP/$Port"
            return 'down'
        }
        $client.EndConnect($async)
        Write-Host "$gw is silent to ICMP but accepts TCP/$Port — it is alive and routing to us"
        return 'up'
    } catch [System.Net.Sockets.SocketException] {
        switch ($_.Exception.SocketErrorCode) {
            # A RESET is an answer: the gateway's stack built and sent it.
            ([System.Net.Sockets.SocketError]::ConnectionRefused) {
                Write-Host "$gw is silent to ICMP and RESET TCP/$Port — a reset is an answer, so it is alive"
                return 'up'
            }
            ([System.Net.Sockets.SocketError]::ConnectionReset) {
                Write-Host "$gw RESET TCP/$Port — a reset is an answer, so it is alive"
                return 'up'
            }
            ([System.Net.Sockets.SocketError]::NetworkUnreachable) {
                Write-Warning "no route from this host to $gw — the packet never left"
                return 'unknown'
            }
            ([System.Net.Sockets.SocketError]::HostUnreachable) {
                Write-Warning "no route from this host to $gw — the packet never left"
                return 'unknown'
            }
            default {
                Write-Warning "$gw answered neither ICMP nor TCP/$Port ($($_.Exception.SocketErrorCode))"
                return 'down'
            }
        }
    } finally {
        $client.Close()
    }
})
