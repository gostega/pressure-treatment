<#
.SYNOPSIS
    Register one surfactor reporter as a scheduled task, with its environment on
    the task and never on the command line.

.DESCRIPTION
    Task Scheduler has no environment section: an XML task is a command line and
    a principal, and that is all. So the honest Windows equivalent of systemd's
    `EnvironmentFile=` is a small launcher script with an ACL on it, which is
    what this writes:

        C:\ProgramData\surfactor\<task>.cmd     SYSTEM + Administrators only
            set SURFACTOR_URL=...
            set SURFACTOR_NODE=17
            set SERVICE_NAME=Spooler
            powershell -NoProfile -ExecutionPolicy Bypass -File "...\Check-WindowsService.ps1"

    and then registers a task whose action is that one file.

    **Why not put them on the command line.** `/TR "powershell -File x.ps1
    -Token abc"` writes the token into %WINDIR%\System32\Tasks\<task> as XML,
    which is world-readable, backed up, and replicated by half the deployment
    tools in the estate. It also becomes the process command line — visible in
    Task Manager, in 4688 process-creation audit events, and in anything that
    ships those to a SIEM (../../CONTRACT.md §Secrets). The launcher is one file
    with one ACL, and its contents never reach argv.

    Better still, keep the token OUT of the launcher too: set
    SURFACTOR_WRITE_TOKEN once as a machine environment variable and every task
    running as SYSTEM inherits it. -WriteToken is here for estates that would
    rather have it in a file with an ACL than in the machine environment.

.PARAMETER Node
    The node id this reporter owns. One node, one reporter — two tasks reporting
    to one node fight forever and the board marks it contested.

.PARAMETER CheckEnvironment
    Whatever the check itself reads: @{ SERVICE_NAME = 'Spooler' },
    @{ TASK_NAME = 'Nightly backup'; TASK_PATH = '\Backups\' },
    @{ SMB_PATH = '\\fs01\data' }. Each reporter's .NOTES lists its variables.

.PARAMETER RunAs
    SYSTEM (the default) or a group managed service account ('CORP\svc-surf$').
    A normal domain account needs its password stored with the task, which is
    the thing this script exists to avoid; use a gMSA or SYSTEM.

.EXAMPLE
    .\Register-SurfactorReporter.ps1 -TaskName 'surfactor spooler' `
        -Reporter C:\ops\surfactor\Check-WindowsService.ps1 -Node 21 `
        -EveryMinutes 1 -CheckEnvironment @{ SERVICE_NAME = 'Spooler' }

.EXAMPLE
    The worked example this directory is written around — the TCP port check
    against mail01:587, the same one the systemd and Docker wrappers run:

    .\Register-SurfactorReporter.ps1 -TaskName 'surfactor mail01 587' `
        -Reporter C:\ops\surfactor\Check-TcpPort.ps1 -Node 17 -EveryMinutes 1 `
        -Arguments '-TargetHost mail01 -Port 587'

.NOTES
    Run it elevated. It reads SURFACTOR_URL from your environment if -Url is not
    given, and prints the expect_every to set on the node when it is done.
#>

[CmdletBinding()]
param(
    [Parameter(Mandatory = $true)][string]$TaskName,
    [Parameter(Mandatory = $true)][string]$Reporter,
    [Parameter(Mandatory = $true)][int]$Node,
    [int]$EveryMinutes = 5,
    [string]$Url = $env:SURFACTOR_URL,
    [string]$ReportedBy,
    [string]$WriteToken,
    [hashtable]$CheckEnvironment = @{},
    # Arguments for the reporter itself. Anything sensitive belongs in
    # -CheckEnvironment instead: this ends up in the launcher AND in argv.
    [string]$Arguments = '',
    [string]$RunAs = 'SYSTEM',
    [string]$LauncherDirectory = 'C:\ProgramData\surfactor',
    [int]$TimeLimitMinutes = 5,
    [switch]$Force
)

$ErrorActionPreference = 'Stop'

if (-not (Test-Path -LiteralPath $Reporter)) {
    throw "reporter not found: $Reporter (copy the whole reporters\powershell folder — every one dot-sources Report-Surfactor.ps1 beside it)"
}
if (-not $Url) {
    throw 'no -Url and no $env:SURFACTOR_URL'
}

# cmd.exe has no quoting that survives these, and a launcher that silently
# truncates a token is a 401 nobody can find. Refuse rather than mangle.
function Assert-CmdSafe {
    param([string]$Name, [string]$Value)
    if ($Value -match '[&|^<>%!"]') {
        # No backslash escapes in PowerShell: writing \" inside a double-quoted
        # string ends the string. Naming the character wins over quoting it.
        throw "$Name contains a character cmd.exe will not carry (& | ^ < > % ! or a double quote). Set it as a machine environment variable instead, or change the value."
    }
}

$vars = [ordered]@{
    SURFACTOR_URL  = $Url
    SURFACTOR_NODE = "$Node"
}
if ($ReportedBy) { $vars['SURFACTOR_REPORTED_BY'] = $ReportedBy }
if ($WriteToken) { $vars['SURFACTOR_WRITE_TOKEN'] = $WriteToken }
foreach ($k in $CheckEnvironment.Keys) { $vars[$k] = [string]$CheckEnvironment[$k] }
foreach ($k in $vars.Keys) { Assert-CmdSafe -Name $k -Value $vars[$k] }

New-Item -ItemType Directory -Force -Path $LauncherDirectory | Out-Null

$safeName = ($TaskName -replace '[^A-Za-z0-9._-]', '-')
$launcher = Join-Path $LauncherDirectory "$safeName.cmd"

$lines = @(
    '@echo off',
    'rem Written by Register-SurfactorReporter.ps1. The environment lives here,',
    'rem behind an ACL, so it never appears on a command line or in the task XML.',
    'rem See reporters/CONTRACT.md section Secrets come from the environment.'
)
foreach ($k in $vars.Keys) { $lines += "set $k=$($vars[$k])" }
$lines += "powershell -NoProfile -NonInteractive -ExecutionPolicy Bypass -WindowStyle Hidden -File `"$Reporter`" $Arguments"
# The reporter exits with the check's own code (0 up, 1 down, 2 degraded,
# 3 unknown) and cmd must hand that on, so Task Scheduler's "Last Run Result"
# says what the check said.
$lines += 'exit /b %ERRORLEVEL%'

Set-Content -LiteralPath $launcher -Value $lines -Encoding ASCII

# SYSTEM and Administrators, nothing else, no inheritance. This is the file the
# token is in.
$acl = Get-Acl -LiteralPath $launcher
$acl.SetAccessRuleProtection($true, $false)
foreach ($rule in @($acl.Access)) { $null = $acl.RemoveAccessRule($rule) }
foreach ($who in @('NT AUTHORITY\SYSTEM', 'BUILTIN\Administrators')) {
    $acl.AddAccessRule((New-Object System.Security.AccessControl.FileSystemAccessRule(
        $who, 'FullControl', 'None', 'None', 'Allow')))
}
if ($RunAs -ne 'SYSTEM') {
    $acl.AddAccessRule((New-Object System.Security.AccessControl.FileSystemAccessRule(
        $RunAs, 'ReadAndExecute', 'None', 'None', 'Allow')))
}
Set-Acl -LiteralPath $launcher -AclObject $acl
Write-Host "launcher: $launcher (SYSTEM + Administrators only)"

$action = New-ScheduledTaskAction -Execute 'cmd.exe' -Argument "/c `"$launcher`""

# Repeat for ever. [TimeSpan]::MaxValue is the documented way and is rejected by
# some older builds, so fall back to ten years rather than failing here.
try {
    $trigger = New-ScheduledTaskTrigger -Once -At (Get-Date).AddMinutes(1) `
        -RepetitionInterval (New-TimeSpan -Minutes $EveryMinutes) `
        -RepetitionDuration ([TimeSpan]::MaxValue)
} catch {
    $trigger = New-ScheduledTaskTrigger -Once -At (Get-Date).AddMinutes(1) `
        -RepetitionInterval (New-TimeSpan -Minutes $EveryMinutes) `
        -RepetitionDuration (New-TimeSpan -Days 3650)
}

$principal = if ($RunAs -eq 'SYSTEM') {
    New-ScheduledTaskPrincipal -UserId 'NT AUTHORITY\SYSTEM' -LogonType ServiceAccount -RunLevel Highest
} else {
    # A gMSA registers with LogonType Password and no password to store, which
    # is the only account type besides SYSTEM this script will set up.
    New-ScheduledTaskPrincipal -UserId $RunAs -LogonType Password -RunLevel Highest
}

# IgnoreNew is the one that matters: a check that hangs must not stack up behind
# itself, and a run that is killed reports nothing — the node goes stale, and
# stale is grey, which is the right answer for a check that never finished.
$settings = New-ScheduledTaskSettingsSet `
    -MultipleInstances IgnoreNew `
    -ExecutionTimeLimit (New-TimeSpan -Minutes $TimeLimitMinutes) `
    -StartWhenAvailable `
    -AllowStartIfOnBatteries -DontStopIfGoingOnBatteries `
    -RestartCount 0

Register-ScheduledTask -TaskName $TaskName -Action $action -Trigger $trigger `
    -Principal $principal -Settings $settings -Force:$Force | Out-Null

$expect = $EveryMinutes * 60 * 3
Write-Host ""
Write-Host "registered '$TaskName': $Reporter every $EveryMinutes min as $RunAs"
Write-Host "run it once now:  Start-ScheduledTask -TaskName '$TaskName'"
Write-Host "read the result:  (Get-ScheduledTaskInfo -TaskName '$TaskName').LastTaskResult   # 0 up, 1 down, 2 degraded, 3 unknown"
Write-Host ""
Write-Host "then set expect_every on node $Node — interval x 3, so the board notices when this task stops:"
Write-Host "  Invoke-RestMethod -Method Patch -Uri '$Url/api/nodes/$Node' -ContentType application/json -Body '{""expect_every"": $expect}'"
