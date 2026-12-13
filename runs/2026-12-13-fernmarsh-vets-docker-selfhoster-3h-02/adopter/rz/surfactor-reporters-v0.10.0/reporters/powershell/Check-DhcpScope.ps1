<#
.SYNOPSIS
    "Is this DHCP scope going to run out of addresses?" — the server-side half
    of the DHCP question, on the Windows DHCP server itself.

.DESCRIPTION
    ../bash/dhcp-lease.sh asks from the WIRE: it has a real DHCP conversation
    and finds out whether anything answers on that broadcast domain. This one
    asks from INSIDE the server, where you can see the thing the wire cannot —
    how much of the pool is left. They answer different halves of the same
    question and neither replaces the other:

        the wire   proves a client would get an answer; blind to the pool
        the server proves the pool has room; blind to relays, VLANs and
                   whether the service is reachable from where clients are

        Demo-seed node: "DHCP lease issued"
        Schedule:       every 5 min         expect_every: 900

    What it can conclude

        up        every scope in range is Active and has more than
                  -DegradedBelowPercent of its addresses free.
        degraded  a scope is at or under the free-address threshold. This is the
                  amber that buys you a morning: the pool is filling and nobody
                  has been turned away yet. ASSERTED here, from a threshold this
                  reporter owns — surfactor holds no thresholds and would never
                  derive it (ADR 0009).
        down      a scope is exhausted (no free addresses), or a scope that
                  should be serving is Inactive. Clients are being refused right
                  now, or will be as soon as the next one asks.
        unknown   the DhcpServer module is not installed (it comes with the DHCP
                  role and with RSAT), the service will not answer, we are not
                  authorised to read it, or -ScopeId names a scope this server
                  does not have. All of those are the probe being unable to ask.

    What it CANNOT conclude

        THAT CLIENTS CAN REACH IT. This is the whole reason the wire check
        exists as well. A perfectly healthy scope with 80% free is green here
        while the relay on the far switch has been misconfigured all morning and
        not one machine on that VLAN has an address. Run both, on two nodes.

        Anything about the OTHER server in a failover pair. Scope statistics are
        per server, and a failover partner that is down is invisible until the
        day it is needed. One node per server.

        Whether the leases are going to the RIGHT clients. A scope emptied by a
        rogue device sweeping addresses looks exactly like a busy morning, and
        this reads the count, not who holds them.

        Anything about reservations, options, or whether the DNS and gateway
        options handed out are correct — a client can get an address and still
        have no working network.

    Run it as a scheduled task ON the DHCP server, as an account with at least
    read access to the DHCP service. Running it remotely with -ComputerName
    works and moves the failure mode: RPC to a dead server then reports
    `unknown` rather than `down`, which is correct and is also why the node then
    means "we could see the server", not "the server is well".

.EXAMPLE
    $env:SURFACTOR_URL = 'http://surfactor.internal:9090'
    $env:SURFACTOR_NODE = '173'
    .\Check-DhcpScope.ps1 -ScopeId 10.0.4.0 -DegradedBelowPercent 15

.EXAMPLE
    schtasks /Create /SC MINUTE /MO 5 /TN "surfactor DHCP scope" /TR `
      "powershell -NoProfile -ExecutionPolicy Bypass -File C:\ops\surfactor\Check-DhcpScope.ps1 -ScopeId 10.0.4.0"
#>

[CmdletBinding()]
param(
    # One or more scopes. Omit to read every scope on the server, which makes
    # the node mean "all scopes" — fine for a small site, and a lamp that says
    # very little on a big one. Name them where you can.
    [string[]]$ScopeId,
    # The DHCP server to read. Local by default.
    [string]$ComputerName,
    # At or under this percentage of addresses free: degraded.
    [int]$DegradedBelowPercent = 15,
    # Scopes in this state are skipped rather than judged — a scope you have
    # deliberately disabled is not an outage.
    [switch]$IgnoreInactive
)

. "$PSScriptRoot\Report-Surfactor.ps1"

exit (Invoke-SurfactorCheck {
    if (-not (Get-Command Get-DhcpServerv4ScopeStatistics -ErrorAction SilentlyContinue)) {
        Write-Warning 'the DhcpServer module is not available here (install the DHCP role or RSAT)'
        return 'unknown'    # could not check: the probe itself is not installed
    }

    $common = @{ ErrorAction = 'Stop' }
    if ($ComputerName) { $common['ComputerName'] = $ComputerName }

    try {
        $scopes = Get-DhcpServerv4Scope @common
        $stats = Get-DhcpServerv4ScopeStatistics @common
    } catch {
        # RPC refused, service stopped, not authorised, no such server. Every
        # one of those is us being unable to ask, and none of them is evidence
        # that clients are not getting addresses.
        Write-Warning "cannot read DHCP scope statistics: $($_.Exception.Message)"
        return 'unknown'
    }

    if ($ScopeId) {
        $wanted = $ScopeId | ForEach-Object { [string]$_ }
        $missing = $wanted | Where-Object { $_ -notin ($scopes.ScopeId | ForEach-Object { [string]$_ }) }
        if ($missing) {
            # A scope we were told to watch and cannot find is a broken probe
            # configuration, not an empty pool.
            Write-Warning "this server has no scope $($missing -join ', ') — check the reporter's -ScopeId"
            return 'unknown'
        }
        $scopes = $scopes | Where-Object { [string]$_.ScopeId -in $wanted }
        $stats = $stats | Where-Object { [string]$_.ScopeId -in $wanted }
    }

    if (-not $stats) {
        Write-Warning 'no scopes to report on'
        return 'unknown'
    }

    $worst = 'up'
    $notes = @()
    foreach ($s in $stats) {
        $scope = $scopes | Where-Object { [string]$_.ScopeId -eq [string]$s.ScopeId } | Select-Object -First 1
        $state = if ($scope) { [string]$scope.State } else { 'Unknown' }

        if ($state -ne 'Active') {
            if ($IgnoreInactive) {
                $notes += "$($s.ScopeId) $state (ignored)"
                continue
            }
            # A scope that should be serving and is not is an outage for
            # everyone on it, whatever the free count says.
            $notes += "$($s.ScopeId) is $state"
            $worst = 'down'
            continue
        }

        $free = [int]$s.Free
        $inUse = [int]$s.InUse
        $total = $free + $inUse
        if ($total -le 0) {
            $notes += "$($s.ScopeId) reports no addresses at all"
            if ($worst -ne 'down') { $worst = 'unknown' }
            continue
        }
        $pct = [Math]::Round(100.0 * $free / $total, 1)
        $notes += "$($s.ScopeId): $free free of $total ($pct%)"

        if ($free -le 0) {
            $worst = 'down'                 # exhausted: the next client is refused
        } elseif ($pct -le $DegradedBelowPercent -and $worst -ne 'down') {
            $worst = 'degraded'             # filling, and nobody turned away yet
        }
    }

    $summary = $notes -join '; '
    switch ($worst) {
        'down'     { Write-Warning "DHCP: $summary"; return 'down' }
        'degraded' { Write-Warning "DHCP (threshold ${DegradedBelowPercent}% free): $summary"; return 'degraded' }
        'unknown'  { Write-Warning "DHCP: $summary"; return 'unknown' }
        default    { Write-Host "DHCP: $summary"; return 'up' }
    }
})
