<#
.SYNOPSIS
    "Does THIS resolver answer THIS question, correctly?" — the Windows half of
    ../bash/dns-answer.sh.

.DESCRIPTION
    Not "is 53 open", and not "does the name resolve from here". A resolver that
    is listening, has lost its forwarders and answers SERVFAIL for everything
    passes a port check; a DC whose zone stopped transferring three weeks ago
    passes "does the name resolve". This asks a NAMED resolver a NAMED question
    and compares the answer to the one you said to expect.

        Demo-seed node: "Internal DNS answers", "External DNS resolution"
        Schedule:       every 60 s          expect_every: 180

    What it can conclude

        up        the resolver answered, and (with -Expect) with the answer you
                  named.
        down      it answered and the answer was wrong or empty — NXDOMAIN for a
                  name that exists, SERVFAIL, a record pointing somewhere it
                  should not. Doing the job badly is a check that ran.
        down      (-Subject resolver, the default) it did not answer at all. The
                  node names the resolver, so its silence IS the failure.
        unknown   (-Subject record) it did not answer at all. The node names
                  something a ZONE is about and this resolver is only the road
                  to it — a broken road tells us nothing about the destination.
        unknown   Resolve-DnsName is unavailable (it ships in the DnsClient
                  module on Windows 8 / Server 2012 and later, and is absent on
                  PowerShell 7 for Linux).

    The two subjects, and why one outage gives two honest answers

        -Subject resolver   "Internal DNS answers" — the resolver is what the
                            node claims about. Silence is a failed claim: down.
        -Subject record     "AD zone: Kerberos SRV" behind a forwarder — the
                            node claims something about a zone, and this
                            resolver is the road. Silence: unknown.

        reporters/lab shows exactly this: one dead resolver, one node red and
        one grey in the same second, both right. The other way round paints a
        healthy directory red because a forwarder died, and the path then breaks
        at the wrong stop.

    What it CANNOT conclude

        Nothing about any resolver but the one in -Server; this is a direct
        query and never a walk of the client's own resolver list, deliberately,
        so the node means one machine. Nothing about DNSSEC validation, about
        recursion, or about whether clients are configured to use this resolver
        at all. And nothing about the record beyond the string you gave it:
        -Expect is your assertion, so a record that legitimately changed reports
        `down` until you update the reporter. Put the expected value in the
        node's description.

    -DnsOnly and -NoHostsFile are not optional decoration. Without them
    Resolve-DnsName will happily answer from the local cache or from
    %SystemRoot%\System32\drivers\etc\hosts and report `up` for a resolver that
    never received a packet — the Windows shape of the `dig +short` trap the
    bash reporter documents.

.EXAMPLE
    $env:SURFACTOR_URL = 'http://surfactor.internal:9090'
    $env:SURFACTOR_NODE = '125'
    .\Check-DnsAnswer.ps1 -Server 10.0.0.53 -Name mail.corp.example -Expect 10.0.4.25

.EXAMPLE
    Register it, with the token in the task account's environment and never on
    the command line:

    schtasks /Create /SC MINUTE /MO 1 /TN "surfactor internal DNS" /TR `
      "powershell -NoProfile -ExecutionPolicy Bypass -File C:\ops\surfactor\Check-DnsAnswer.ps1 -Server 10.0.0.53 -Name mail.corp.example -Expect 10.0.4.25"
#>

[CmdletBinding()]
param(
    # The resolver to ask, by address. A name here would need a resolver to
    # find, which is the thing under test.
    [Parameter(Mandatory = $true)][string]$Server,
    [Parameter(Mandatory = $true)][string]$Name,
    [ValidateSet('A', 'AAAA', 'MX', 'SRV', 'TXT', 'PTR', 'CNAME', 'NS', 'SOA')]
    [string]$Type = 'A',
    # The answer you expect. Omitting it means "any answer will do", which is a
    # much weaker claim — set it.
    [string]$Expect,
    # 'resolver': the node is about this server, so silence is down.
    # 'record':   the node is about the zone, so silence is unknown.
    [ValidateSet('resolver', 'record')][string]$Subject = 'resolver',
    [int]$TimeoutSeconds = 3
)

. "$PSScriptRoot\Report-Surfactor.ps1"

exit (Invoke-SurfactorCheck {
    if (-not (Get-Command Resolve-DnsName -ErrorAction SilentlyContinue)) {
        Write-Warning 'Resolve-DnsName is not available on this host (DnsClient module)'
        return 'unknown'    # could not check: the probe itself is not installed
    }

    # The state a silent resolver earns. This is the whole -Subject switch.
    $silence = if ($Subject -eq 'record') { 'unknown' } else { 'down' }

    $answers = $null
    try {
        # -DnsOnly and -NoHostsFile: ask the WIRE, not the cache and not the
        # hosts file. Without them a dead resolver can still answer `up`.
        $answers = Resolve-DnsName -Name $Name -Type $Type -Server $Server `
            -DnsOnly -NoHostsFile -QuickTimeout:$false -ErrorAction Stop |
            Where-Object { $_.QueryType -eq $Type -or $_.Type -eq $Type }
    } catch {
        $msg = $_.Exception.Message
        # Windows folds "the server never answered" and "the server said no"
        # into the same terminating error, so the message is the only thing
        # that separates them — and getting it wrong is the difference between
        # a red lamp and a grey one.
        if ($msg -match 'timeout|timed out|unreachable|no response|could not be contacted|DNS server failure|SERVFAIL') {
            Write-Warning "$Server did not answer: $msg"
            return $silence
        }
        if ($msg -match 'does not exist|Name does not|NXDOMAIN|not found') {
            # It answered, and its answer was "no such name". That is the
            # resolver running and failing to resolve a name we said exists.
            Write-Warning "$Server says $Name does not exist"
            return 'down'
        }
        Write-Warning "no verdict from $Server for $Type $Name : $msg"
        return 'unknown'    # an error we cannot attribute is not a verdict
    }

    if (-not $answers -or $answers.Count -eq 0) {
        Write-Warning "$Server returned no $Type answer for $Name"
        return 'down'       # answered, with nothing
    }

    # The record data field is named per type: IPAddress for A/AAAA,
    # NameExchange for MX, NameTarget for SRV/CNAME/NS, Strings for TXT.
    $values = @()
    foreach ($a in $answers) {
        foreach ($prop in 'IPAddress', 'IP4Address', 'IP6Address', 'NameHost',
                          'NameExchange', 'NameTarget', 'Strings') {
            if ($a.PSObject.Properties.Name -contains $prop -and $a.$prop) {
                $values += ($a.$prop | ForEach-Object { [string]$_ })
            }
        }
    }
    $values = $values | Where-Object { $_ } | Select-Object -Unique
    if (-not $values) {
        Write-Warning "$Server answered for $Name but with no readable record data"
        return 'unknown'    # bytes, but nothing we can compare
    }

    if ($Expect) {
        $wanted = $Expect.TrimEnd('.')
        $hit = $values | Where-Object { $_.TrimEnd('.') -eq $wanted }
        if ($hit) {
            Write-Host "$Server answers $Type $Name -> $($values -join ', ') (as expected)"
            return 'up'
        }
        Write-Warning "$Server answers $Type $Name -> $($values -join ', '); expected '$Expect' — answering wrongly is still a no"
        return 'down'
    }

    Write-Host "$Server answers $Type $Name -> $($values -join ', ')"
    return 'up'
})
