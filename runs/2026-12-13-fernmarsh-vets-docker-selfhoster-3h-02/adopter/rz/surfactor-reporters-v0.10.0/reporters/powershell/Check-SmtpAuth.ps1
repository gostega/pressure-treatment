<#
.SYNOPSIS
    "Will the submission service accept a real login?" — from Windows.

.DESCRIPTION
    The Windows half of reporters/bash/smtp-auth.sh, and the same claim: not
    "is TCP 587 open" and not "does it greet me", but a genuine AUTH exchange
    with a real account, over STARTTLS, read for the server's reply code.

        Demo-seed node: "SMTP AUTH accepted" (Email Flow, stop 6)
        Schedule:       every 5 min          expect_every: 900

    Written against System.Net.Sockets directly rather than with a mail
    library, for two reasons. Send-MailMessage is obsolete, and every way of
    using it that authenticates also SENDS something — this reporter must not,
    because a probe that submits a message every five minutes is a probe that
    fills somebody's mailbox and needs send rights it should not have. And
    System.Net.Mail.SmtpClient reports a failed authentication and an
    unreachable host through the same exception type, which is precisely the
    distinction the reporter contract turns on. Speaking SMTP by hand is fifty
    lines and it can tell the difference.

    ── What it can conclude ────────────────────────────────────────────────

        up        235. It ran the authentication and said yes.
        degraded  it greeted us and then something was MISSING rather than
                  wrong: no AUTH advertised at all, or STARTTLS required by
                  our configuration and not offered. Answering, and in no
                  state to take a submission.
        down      535 / 534 / 538. It ran the authentication and refused it.
        unknown   no greeting, no connection, a name that will not resolve, a
                  4xx temporary failure, or a transcript with no verdict in it.

    ── Why a refused CONNECTION is 'unknown' here ──────────────────────────

    Check-TcpPort.ps1 calls a refused connection 'down' and this file calls it
    'unknown'. Two nodes, two questions: "TCP 587 accepting" is about the port,
    so a refusal is its answer and it goes red; "SMTP AUTH accepted" is about
    the authentication stack, and a connection that never produced a greeting
    exercised none of it. Give both nodes to the same server and a dead mail
    host reads TCP red, AUTH grey — one outage, two honest answers, and the red
    one names the stop that failed.

    ── The test account is part of the check ───────────────────────────────

    'down' means the server refused THIS account, which is news about the
    service only while the account is sound. Give it a dedicated mailbox used
    by nothing else, exempt from expiry and from lockout, with no send rights
    (this reporter quits after AUTH and never submits anything), and rotate its
    password on a calendar rather than during an outage.

    ── Credentials ─────────────────────────────────────────────────────────

    From the environment, never from the command line: SMTP_USER and
    SMTP_PASSWORD. A password in argv is in the Task Scheduler XML, in the
    command line of a process anyone can list, and in the transcript of
    anything that logs its own invocation (CONTRACT.md §Secrets). Put it in the
    task account's environment, or in a machine-scoped variable the account can
    read.

        SMTP_USER       required   the probe account
        SMTP_PASSWORD   required   its password
        SMTP_STARTTLS   require    require | implicit | off
        SMTP_TLS_VERIFY 1          0 to accept any certificate

.EXAMPLE
    $env:SURFACTOR_URL  = 'http://surfactor.internal:9090'
    $env:SURFACTOR_NODE = '23'
    $env:SMTP_USER      = 'surfactor-smtp-probe@corp.example'
    $env:SMTP_PASSWORD  = '...'      # from the task account's environment
    .\Check-SmtpAuth.ps1 -TargetHost mail01.corp.example

.EXAMPLE
    Register it, with every secret coming from the task account's environment
    and none from this line:

    schtasks /Create /SC MINUTE /MO 5 /TN "surfactor smtp auth" /TR `
      "powershell -NoProfile -ExecutionPolicy Bypass -File C:\ops\surfactor\Check-SmtpAuth.ps1 -TargetHost mail01.corp.example"
#>

[CmdletBinding()]
param(
    # Not "Host": $Host is an automatic variable in PowerShell.
    [Parameter(Mandatory = $true)][string]$TargetHost,
    [int]$Port = 587,
    [ValidateSet('LOGIN', 'PLAIN')][string]$AuthMechanism = 'LOGIN',
    [int]$TimeoutSeconds = 15
)

. "$PSScriptRoot\Report-Surfactor.ps1"

function Read-SmtpReply {
    <#
    .SYNOPSIS
        Read one complete SMTP reply, multi-line included.
    .DESCRIPTION
        A reply is `NNN-text` for every line but the last, which is `NNN text`.
        Reading one line and stopping is the classic way to end up parsing the
        first line of an EHLO response and concluding that a server advertises
        nothing.
    #>
    param([System.IO.StreamReader]$Reader)

    $lines = New-Object System.Collections.Generic.List[string]
    while ($true) {
        $line = $Reader.ReadLine()
        if ($null -eq $line) { break }            # the server hung up
        $lines.Add($line) | Out-Null
        if ($line -match '^\d{3} ') { break }     # space, not hyphen: the last line
    }
    return ($lines -join "`n")
}

function Write-Smtp {
    param([System.IO.StreamWriter]$Writer, [string]$Line)
    $Writer.Write($Line + "`r`n")
    $Writer.Flush()
}

exit (Invoke-SurfactorCheck {
    $user = $env:SMTP_USER
    $password = $env:SMTP_PASSWORD
    if (-not $user -or -not $password) {
        Write-Warning 'SMTP_USER and SMTP_PASSWORD must be set in the environment'
        return 'unknown'        # could not check: no credential to authenticate with
    }
    $startTls = if ($env:SMTP_STARTTLS) { $env:SMTP_STARTTLS.ToLowerInvariant() } else { 'require' }
    if ($startTls -notin @('require', 'implicit', 'off')) {
        Write-Warning "SMTP_STARTTLS must be require|implicit|off, not '$startTls'"
        return 'unknown'        # could not check: our own configuration
    }
    $verify = $env:SMTP_TLS_VERIFY -ne '0'

    $client = New-Object System.Net.Sockets.TcpClient
    $stream = $null
    try {
        $async = $client.BeginConnect($TargetHost, $Port, $null, $null)
        if (-not $async.AsyncWaitHandle.WaitOne([TimeSpan]::FromSeconds($TimeoutSeconds))) {
            Write-Warning "no connection to ${TargetHost}:$Port within ${TimeoutSeconds}s"
            return 'unknown'    # could not check: nothing to authenticate against
        }
        $client.EndConnect($async)
        $client.ReceiveTimeout = $TimeoutSeconds * 1000
        $client.SendTimeout = $TimeoutSeconds * 1000

        $stream = $client.GetStream()

        # A callback that returns $true is how "do not verify" is spelled here;
        # the default is real verification against the machine's trust store.
        $validate = if ($verify) { $null } else { { param($s, $c, $ch, $e) $true } }

        if ($startTls -eq 'implicit') {
            $ssl = New-Object System.Net.Security.SslStream($stream, $false, $validate)
            $ssl.AuthenticateAsClient($TargetHost)
            $stream = $ssl
        }

        $reader = New-Object System.IO.StreamReader($stream, [System.Text.Encoding]::ASCII)
        $writer = New-Object System.IO.StreamWriter($stream, [System.Text.Encoding]::ASCII)

        $greeting = Read-SmtpReply -Reader $reader
        if ($greeting -notmatch '^220') {
            Write-Warning "no SMTP greeting from ${TargetHost}:$Port"
            return 'unknown'    # could not check: it never spoke SMTP to us
        }

        $helo = [System.Net.Dns]::GetHostEntry([string]$env:COMPUTERNAME).HostName
        Write-Smtp -Writer $writer -Line "EHLO $helo"
        $ehlo = Read-SmtpReply -Reader $reader

        if ($startTls -eq 'require') {
            if ($ehlo -notmatch 'STARTTLS') {
                Write-Warning "STARTTLS required and not offered by ${TargetHost}:$Port"
                return 'degraded'   # answering, and refusing to protect the credential
            }
            Write-Smtp -Writer $writer -Line 'STARTTLS'
            $ready = Read-SmtpReply -Reader $reader
            if ($ready -notmatch '^220') {
                Write-Warning "STARTTLS refused: $ready"
                return 'degraded'   # answering, and the upgrade failed
            }
            $ssl = New-Object System.Net.Security.SslStream($stream, $false, $validate)
            $ssl.AuthenticateAsClient($TargetHost)
            $stream = $ssl
            $reader = New-Object System.IO.StreamReader($stream, [System.Text.Encoding]::ASCII)
            $writer = New-Object System.IO.StreamWriter($stream, [System.Text.Encoding]::ASCII)
            # RFC 3207: everything the server said before STARTTLS is discarded.
            Write-Smtp -Writer $writer -Line "EHLO $helo"
            $ehlo = Read-SmtpReply -Reader $reader
        }

        if ($ehlo -notmatch 'AUTH') {
            Write-Warning "${TargetHost}:$Port greeted us and advertised no AUTH — nobody can submit"
            return 'degraded'   # answering, and in no state to take a submission
        }

        $b64 = { param($s) [Convert]::ToBase64String([System.Text.Encoding]::UTF8.GetBytes($s)) }
        if ($AuthMechanism -eq 'PLAIN') {
            Write-Smtp -Writer $writer -Line ('AUTH PLAIN ' + (& $b64 ("`0" + $user + "`0" + $password)))
        } else {
            Write-Smtp -Writer $writer -Line 'AUTH LOGIN'
            if ((Read-SmtpReply -Reader $reader) -notmatch '^334') {
                Write-Warning 'the server would not start an AUTH LOGIN exchange'
                return 'unknown'    # could not check: it changed its mind about AUTH
            }
            Write-Smtp -Writer $writer -Line (& $b64 $user)
            if ((Read-SmtpReply -Reader $reader) -notmatch '^334') {
                Write-Warning 'the server did not ask for the password'
                return 'unknown'    # could not check: no verdict was reached
            }
            Write-Smtp -Writer $writer -Line (& $b64 $password)
        }

        $verdict = Read-SmtpReply -Reader $reader
        # QUIT politely; whether it works changes nothing.
        try { Write-Smtp -Writer $writer -Line 'QUIT' } catch { }

        # The reply code IS the verdict. Nothing below prints $verdict when it
        # could contain anything we sent — the server's own text is safe, and
        # the client half of the exchange (which carries the base64 password)
        # is never read back or logged.
        switch -Regex ($verdict) {
            '^235' {
                Write-Host "smtp-auth: AUTH $AuthMechanism accepted for $user by ${TargetHost}:$Port"
                return 'up'
            }
            '^(535|534|538)' {
                Write-Warning "authentication REFUSED by ${TargetHost}:$Port : $verdict"
                return 'down'       # it ran the authentication and said no
            }
            '^4' {
                Write-Warning "temporary failure: $verdict"
                return 'unknown'    # could not check: come back later
            }
        }
        Write-Warning "no AUTH verdict in the reply: $verdict"
        return 'unknown'            # could not check: a reply we cannot read
    } catch [System.Net.Sockets.SocketException] {
        # Every socket failure here is a failure to ASK: a name that will not
        # resolve, a refusal, a reset. None of them exercised the authentication
        # stack, so none of them may say 'down'.
        Write-Warning "cannot reach ${TargetHost}:$Port — $($_.Exception.Message)"
        return 'unknown'
    } catch [System.Security.Authentication.AuthenticationException] {
        Write-Warning "TLS would not negotiate with ${TargetHost}:$Port — $($_.Exception.Message)"
        return 'unknown'            # could not check: no session to authenticate in
    } finally {
        if ($stream) { $stream.Dispose() }
        $client.Close()
    }
})
