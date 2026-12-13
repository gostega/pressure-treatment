<#
.SYNOPSIS
    "Is the print queue moving?" — the spooler's state plus what is sitting in
    the queue and for how long.

.DESCRIPTION
    Printing fails in a way monitoring usually misses: nothing is down. The
    server pings, the spooler is Running, the share is there — and every job
    submitted since 09:20 is still in the queue. The only evidence is the queue
    itself, so that is what this reads.

    Two thresholds, and they mean different things:

        oldest job older than -StuckMinutes   down     jobs go in and nothing
                                                       comes out: the queue is
                                                       not moving, which is the
                                                       exact claim of the node
        count at or above -MaxJobs, none
          older than StuckMinutes             degraded a backlog that is moving
                                                       is still a backlog
        a job or printer in an error state
          (Error, Offline, PaperOut,
           UserIntervention, Blocked)         degraded somebody has to walk to it
        empty queue, spooler Running          up
        spooler Stopped or Paused             down     checked; nothing can print
        no such printer, spooler unreadable,
          PrintManagement absent, RPC to the
          print server failed                 unknown

        Demo-seed node: "Print server answers" (Printing, stop 1)
        Schedule:       every 2 min          expect_every: 420

    The companion lamp is Check-WindowsService.ps1 on `Spooler` — the seeded
    Printing path carries both, because "the spooler process exists" and "paper
    comes out" are different claims and only the second one is what anybody
    wanted.

    WHAT IT CANNOT CONCLUDE:

    * **That printing works, when the queue is empty.** This is the trap worth
      naming: an empty queue is reported `up` because for the claim *the queue is
      moving* nothing stuck is that claim being true — but nobody printed, so
      nothing was proved. Read it as "no evidence of a jam", not "a document
      would come out". The end-to-end version of this check submits a page to a
      real printer, and nobody wants that every two minutes.
    * **Which printer is at fault, on a server with fifty of them.** With no
      -PrinterName it takes the worst answer across every local queue, so one
      jammed queue reddens the node for the whole print server. That is usually
      right for a path stop, and where it is not, give the queue that matters its
      own node and its own instance of this reporter — one node, one reporter
      (CONTRACT.md).
    * **Anything about a print server it is not running on.** No -ComputerName
      here: Get-PrintJob across RPC turns a firewall rule and a dead spooler into
      the same answer. Run it on the print server, as a scheduled task under
      SYSTEM.

.EXAMPLE
    $env:SURFACTOR_URL = 'http://surfactor.internal:9090'
    $env:SURFACTOR_NODE = '22'
    .\Check-PrintQueue.ps1 -PrinterName 'HR-Floor2' -StuckMinutes 10

.EXAMPLE
    Register it, reading the token from the task account's environment and never
    from the command line:

    schtasks /Create /SC MINUTE /MO 2 /RU SYSTEM /TN "surfactor print queue" /TR `
      "powershell -NoProfile -ExecutionPolicy Bypass -File C:\ops\surfactor\Check-PrintQueue.ps1"

.NOTES
    Environment (parameters default to these, so the scheduled task carries no
    arguments — see ../CONTRACT.md §Secrets):

        PRINT_QUEUE            printer name(s), comma-separated   default all local queues
        PRINT_MAX_JOBS         backlog that means degraded        default 20
        PRINT_STUCK_MINUTES    age of the oldest job that means down   default 15
#>

[CmdletBinding()]
param(
    [string[]]$PrinterName = $(if ($env:PRINT_QUEUE) { $env:PRINT_QUEUE -split ',' | ForEach-Object { $_.Trim() } } else { @() }),
    [int]$MaxJobs = $(if ($env:PRINT_MAX_JOBS) { [int]$env:PRINT_MAX_JOBS } else { 20 }),
    [int]$StuckMinutes = $(if ($env:PRINT_STUCK_MINUTES) { [int]$env:PRINT_STUCK_MINUTES } else { 15 })
)

. "$PSScriptRoot\Report-Surfactor.ps1"

# Worst answer wins, and unknown outranks up: a queue we could not read is a
# queue we cannot vouch for.
$script:Rank = @{ 'down' = 3; 'degraded' = 2; 'unknown' = 1; 'up' = 0 }

# Job and printer statuses that mean a human has to do something. They are flag
# enums rendered as comma-separated text, so this matches on substrings.
$script:AttentionStates = @('Error', 'Offline', 'PaperOut', 'UserIntervention', 'Blocked')

exit (Invoke-SurfactorCheck {
    try {
        $spooler = Get-Service -Name Spooler -ErrorAction Stop
    } catch {
        Write-Warning "print queue: could not read the Spooler service ($($_.Exception.Message))"
        return 'unknown'
    }
    if ([string]$spooler.Status -ne 'Running') {
        # A stopped spooler is a check that ran and failed. Nothing prints, and
        # no amount of reading the queue will change that.
        Write-Warning "print queue: the Spooler service is $($spooler.Status) — nothing can print"
        return 'down'
    }

    if (-not (Get-Command Get-PrintJob -ErrorAction SilentlyContinue)) {
        Write-Warning 'print queue: the PrintManagement module is not available on this box'
        return 'unknown'
    }

    $printers = @()
    try {
        if ($PrinterName.Count -gt 0) {
            foreach ($p in $PrinterName) { $printers += Get-Printer -Name $p -ErrorAction Stop }
        } else {
            $printers = @(Get-Printer -ErrorAction Stop)
        }
    } catch {
        # A printer name that does not exist is a typo, not an outage, and a
        # spooler that will not enumerate told us nothing either way.
        Write-Warning "print queue: could not enumerate printers ($($_.Exception.Message))"
        return 'unknown'
    }

    if ($printers.Count -eq 0) {
        Write-Warning 'print queue: this box has no printers to look at'
        return 'unknown'
    }

    $worst = 'up'
    $note = @()
    foreach ($printer in $printers) {
        $state = 'up'
        $status = [string]$printer.PrinterStatus
        if ($script:AttentionStates | Where-Object { $status -like "*$_*" }) {
            $state = 'degraded'
            $note += "$($printer.Name) is $status"
        }

        $jobs = $null
        try {
            $jobs = @(Get-PrintJob -PrinterName $printer.Name -ErrorAction Stop)
        } catch {
            Write-Warning "print queue: could not read the queue on $($printer.Name) ($($_.Exception.Message))"
            if ($script:Rank['unknown'] -gt $script:Rank[$state]) { $state = 'unknown' }
            if ($script:Rank[$state] -gt $script:Rank[$worst]) { $worst = $state }
            continue
        }

        if ($jobs.Count -gt 0) {
            $submitted = @($jobs | ForEach-Object { $_.SubmittedTime } | Where-Object { $_ })
            $oldestMin = 0
            if ($submitted.Count -gt 0) {
                $oldest = ($submitted | Sort-Object)[0]
                $oldestMin = [int]((Get-Date) - $oldest).TotalMinutes
            }
            $stuckStatus = @($jobs | Where-Object { $j = [string]$_.JobStatus; $script:AttentionStates | Where-Object { $j -like "*$_*" } })

            if ($oldestMin -gt $StuckMinutes) {
                $state = 'down'
                $note += "$($printer.Name): $($jobs.Count) job(s), oldest $oldestMin min — the queue is not moving"
            } elseif ($jobs.Count -ge $MaxJobs) {
                if ($script:Rank['degraded'] -gt $script:Rank[$state]) { $state = 'degraded' }
                $note += "$($printer.Name): $($jobs.Count) job(s) queued, oldest $oldestMin min"
            } elseif ($stuckStatus.Count -gt 0) {
                if ($script:Rank['degraded'] -gt $script:Rank[$state]) { $state = 'degraded' }
                $note += "$($printer.Name): $($stuckStatus.Count) job(s) needing attention"
            }
        }

        if ($script:Rank[$state] -gt $script:Rank[$worst]) { $worst = $state }
    }

    if ($worst -eq 'up') {
        Write-Host "print queue: spooler Running, $($printers.Count) queue(s) moving"
    } else {
        Write-Warning "print queue: $($note -join '; ')"
    }
    return $worst
})
