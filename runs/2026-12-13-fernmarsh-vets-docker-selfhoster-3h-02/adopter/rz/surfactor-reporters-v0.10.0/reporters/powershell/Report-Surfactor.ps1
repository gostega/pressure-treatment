<#
.SYNOPSIS
    The shared surfactor reporter for PowerShell reporters.

.DESCRIPTION
    Dot-source it from a scenario reporter, or run it with a check script block.
    Either way it does one thing: run a check, map its outcome to a state, and
    PATCH that state to surfactor. See ../CONTRACT.md — the rule that matters is
    that a check which could NOT RUN reports 'unknown', never 'down'.

    Dot-sourced:

        . "$PSScriptRoot\Report-Surfactor.ps1"
        exit (Invoke-SurfactorCheck { if (Test-Thing) { 'up' } else { 'down' } })

    Run directly:

        .\Report-Surfactor.ps1 -Check { Test-Connection dc01 -Count 1 -Quiet }

    Environment (never put a token on the command line — CONTRACT.md §Secrets):

        SURFACTOR_URL            base URL, e.g. http://surfactor.internal:9090
        SURFACTOR_NODE           the node id (the Nodes page shows it as #14)
        SURFACTOR_WRITE_TOKEN    optional; sent as Authorization: Bearer
        SURFACTOR_REPORTED_BY    optional; defaults to $env:COMPUTERNAME
        SURFACTOR_TIMEOUT        seconds to wait on surfactor itself (default 5)

    Windows PowerShell 5.1 and PowerShell 7+ both work. No modules to install —
    the machines that most need a reporter are the ones nobody wants to install
    anything on.
#>

[CmdletBinding()]
param(
    # A script block returning 'up' | 'degraded' | 'down' | 'unknown', or $true /
    # $false. Omit it to dot-source this file for its functions only.
    [scriptblock]$Check
)

# The one table, both directions: a check's exit code and the state it means.
$script:SurfactorExitCodes = @{ 'up' = 0; 'down' = 1; 'degraded' = 2; 'unknown' = 3 }

function ConvertTo-SurfactorState {
    <#
    .SYNOPSIS
        Normalise what a check returned into one of the four states.
    .DESCRIPTION
        Anything unrecognised is 'unknown'. That is deliberate: a check whose
        output we cannot read has told us nothing, and "nothing" is grey, never
        red.
    #>
    param([Parameter(ValueFromPipeline = $true)]$Outcome)
    process {
        if ($null -eq $Outcome) { return 'unknown' }
        if ($Outcome -is [bool]) { if ($Outcome) { return 'up' } else { return 'down' } }
        if ($Outcome -is [int]) {
            switch ($Outcome) {
                0 { return 'up' }
                1 { return 'down' }
                2 { return 'degraded' }
                default { return 'unknown' }
            }
        }
        $s = ([string]$Outcome).Trim().ToLowerInvariant()
        if ($script:SurfactorExitCodes.ContainsKey($s)) { return $s }
        return 'unknown'
    }
}

function Send-SurfactorState {
    <#
    .SYNOPSIS
        Send one report. $true if surfactor accepted it, $false otherwise.
    .DESCRIPTION
        A board we cannot reach must never fail the scheduled task that was
        reporting to it, so a delivery failure is a warning and nothing more.
    #>
    param(
        [Parameter(Mandatory = $true)][ValidateSet('up', 'degraded', 'down', 'unknown')][string]$State,
        [string]$Reason
    )

    $url = $env:SURFACTOR_URL
    $node = $env:SURFACTOR_NODE
    if (-not $url -or -not $node) {
        Write-Error 'surfactor: SURFACTOR_URL and SURFACTOR_NODE must be set'
        return $false
    }
    $url = $url.TrimEnd('/')

    $by = if ($env:SURFACTOR_REPORTED_BY) { $env:SURFACTOR_REPORTED_BY } else { $env:COMPUTERNAME }
    if (-not $by) { $by = [System.Net.Dns]::GetHostName() }
    $timeout = if ($env:SURFACTOR_TIMEOUT) { [int]$env:SURFACTOR_TIMEOUT } else { 5 }

    $headers = @{ 'X-Reported-By' = $by; 'Accept' = 'application/json' }
    # The token is read from the environment and never logged.
    if ($env:SURFACTOR_WRITE_TOKEN) {
        $headers['Authorization'] = 'Bearer ' + $env:SURFACTOR_WRITE_TOKEN
    }

    try {
        Invoke-RestMethod -Method Patch -Uri "$url/api/nodes/$node/$State" `
            -Headers $headers -TimeoutSec $timeout | Out-Null
    } catch {
        Write-Warning "surfactor: node $node -> $State not delivered ($($_.Exception.Message)); not failing the job"
        return $false
    }

    $suffix = if ($Reason) { " ($Reason)" } else { '' }
    Write-Host "surfactor: node $node -> $State$suffix"
    return $true
}

function Invoke-SurfactorCheck {
    <#
    .SYNOPSIS
        The whole reporter in one call: run the check, report, return its exit code.
    .DESCRIPTION
        If the script block THROWS, the state is 'unknown' — an exception is a
        probe that broke, and a probe that broke has no opinion about the
        service. That single catch is the no-false-positives rule as it applies
        to PowerShell reporters, and it is why every check here uses
        -ErrorAction Stop: a cmdlet that fails quietly would otherwise return
        $null, and $null read as $false would be a red lamp nobody earned.
    #>
    param([Parameter(Mandatory = $true)][scriptblock]$Check)

    $reason = $null
    try {
        $outcome = & $Check | Select-Object -Last 1
        $state = ConvertTo-SurfactorState -Outcome $outcome
    } catch {
        $state = 'unknown'
        $reason = "check threw $($_.Exception.GetType().Name): $($_.Exception.Message)"
        Write-Warning "surfactor: $reason"
    }

    Send-SurfactorState -State $state -Reason $reason | Out-Null
    return $script:SurfactorExitCodes[$state]
}

# Run directly (not dot-sourced) with a check: be the reporter.
if ($Check) { exit (Invoke-SurfactorCheck -Check $Check) }
