<#
.SYNOPSIS
    "Did the job actually run, and did it work?" — a scheduled task's last
    result read together with how long ago it ran.

.DESCRIPTION
    The two questions have to be asked together. `LastTaskResult = 0` on its own
    is one of the most misleading numbers on Windows: it is the result of the
    last run, and it stays 0 forever after the schedule stops firing. A backup
    task that last succeeded in March reports success today.

    So this reads LastTaskResult and LastRunTime, and applies:

        result 0, ran within MaxAge          up
        result 0, last ran longer ago        StaleState (default degraded)
        result non-zero                      down — it ran and it failed
        0x41301 running now                  unknown — no completed verdict yet
        0x41303 never run, 0x41325 queued    unknown — there is nothing to judge
        0x41302 the task is disabled         unknown — somebody turned it off;
                                             whether that is a fault is not this
                                             reporter's call, and the note says so
        no such task, or the task store
          would not answer                   unknown

    **Why stale is amber and not red.** We hold two observations: the last
    completed run succeeded, and the schedule has stopped firing. The first is
    positive, the second is a real fault, and CONTRACT.md's definition of
    `degraded` is exactly this shape — checked, and something is going wrong that
    may take the path down. It is not `up` (a schedule that has stopped IS a
    fault) and it is not `down` (a job succeeding late is not a job failing).

    **Where silence really is the failure**, declare it rather than letting this
    reporter decide for you. A backup that did not run is a backup that did not
    happen, and there are two ways to say so: `-StaleState down` here, or —
    better — surfactor's dead man's switch on the node itself
    (`"on_timeout": "down"`, CONTRACT.md). Prefer the node setting: it also
    catches this reporter dying, which no reporter can report about itself.

    **Never run is always `unknown`, whatever -StaleState says.** A task that has
    never run has produced no evidence at all, and a task registered five minutes
    ago looks exactly like one that has failed to start for a year.

        Demo-seed node: "Last job completed" (Backups, stop 3)
        Schedule:       every 15 min         expect_every: 2700
                        (for a nightly job: hourly, -MaxAgeMinutes 1500,
                         expect_every 7200)

    WHAT IT CANNOT CONCLUDE:

    * **That the job did what it was for.** Exit code 0 is the task's own claim.
      A backup script that succeeds having backed up nothing exits 0 and lights
      this lamp green. Where that matters, check the outcome (a file's age, a row
      count, a restore test) and let the task result be the second signal.
    * **Anything while the task is mid-run.** 0x41301 is "currently running", not
      a failure — but there is no completed result behind it, so it is grey.
      Schedule this reporter so it does not usually land inside a run; if the job
      legitimately runs for hours, widen MaxAge and accept the grey minutes.
    * **Anything about a task it cannot see.** A task path is case-insensitive
      but exact — `\Backups\Nightly` is not `\Nightly`. A name that is not found
      reports `unknown`, never `down`: a typo in a scheduled task is not an
      outage of the job it meant to watch.

    Uses the ScheduledTasks module (Windows 8 / Server 2012 and later). Where it
    is absent this reports `unknown` rather than parsing
    `schtasks /query /v /fo LIST`, whose column names and date formats are
    localised — guessing at a translated column is how a green lamp becomes a red
    one on a German file server.

.EXAMPLE
    $env:SURFACTOR_URL = 'http://surfactor.internal:9090'
    $env:SURFACTOR_NODE = '33'
    .\Check-ScheduledTask.ps1 -TaskName 'Nightly backup' -TaskPath '\Backups\' -MaxAgeMinutes 1500

.EXAMPLE
    Register it, reading the token from the task account's environment and never
    from the command line:

    schtasks /Create /SC MINUTE /MO 15 /RU SYSTEM /TN "surfactor backup result" /TR `
      "powershell -NoProfile -ExecutionPolicy Bypass -File C:\ops\surfactor\Check-ScheduledTask.ps1"

.NOTES
    Environment (parameters default to these, so the scheduled task carries no
    arguments — see ../CONTRACT.md §Secrets):

        TASK_NAME             the task's name              no default (required)
        TASK_PATH             the folder it lives in       default \
        TASK_MAX_AGE_MINUTES  how old a run may be         default 1500 (25 h)
        TASK_STALE_STATE      degraded | down | unknown    default degraded
#>

[CmdletBinding()]
param(
    [string]$TaskName = $env:TASK_NAME,
    [string]$TaskPath = $(if ($env:TASK_PATH) { $env:TASK_PATH } else { '\' }),
    [int]$MaxAgeMinutes = $(if ($env:TASK_MAX_AGE_MINUTES) { [int]$env:TASK_MAX_AGE_MINUTES } else { 1500 }),
    [ValidateSet('degraded', 'down', 'unknown')]
    [string]$StaleState = $(if ($env:TASK_STALE_STATE) { $env:TASK_STALE_STATE } else { 'degraded' })
)

. "$PSScriptRoot\Report-Surfactor.ps1"

# The task-scheduler result codes that are not verdicts at all. Everything else
# non-zero is a run that finished, and finished badly.
$script:NotAVerdict = @{
    267009 = '0x41301 the task is currently running'
    267010 = '0x41302 the task is disabled'
    267011 = '0x41303 the task has not yet run'
    267045 = '0x41325 the task is queued'
}

exit (Invoke-SurfactorCheck {
    if (-not $TaskName) {
        Write-Warning 'scheduled task: no task name given (-TaskName, or $env:TASK_NAME)'
        return 'unknown'
    }
    if (-not (Get-Command Get-ScheduledTaskInfo -ErrorAction SilentlyContinue)) {
        Write-Warning 'scheduled task: the ScheduledTasks module is not available on this box'
        return 'unknown'
    }

    try {
        # -ErrorAction Stop matters: without it a task that is not there writes
        # an error and returns $null, and $null read as $false would be a red
        # lamp for a task path somebody mistyped.
        $info = Get-ScheduledTaskInfo -TaskName $TaskName -TaskPath $TaskPath -ErrorAction Stop
    } catch {
        Write-Warning "scheduled task: '$TaskPath$TaskName' could not be read ($($_.Exception.Message)) — a task we cannot find is a question we never asked"
        return 'unknown'
    }

    $result = [int]$info.LastTaskResult
    $ran = $info.LastRunTime
    # A task that has never run reports 30/11/1999 or 01/01/1900 depending on the
    # Windows version, so anything before 1990 counts as "no recorded run".
    $ageMin = if ($ran -and $ran -gt [datetime]'1990-01-01') { [int]((Get-Date) - $ran).TotalMinutes } else { $null }
    $when = if ($null -ne $ageMin) { "last ran $ageMin min ago ($ran)" } else { 'no recorded run' }

    if ($script:NotAVerdict.ContainsKey($result)) {
        Write-Warning "scheduled task: $TaskName has no completed result — $($script:NotAVerdict[$result]); $when"
        return 'unknown'
    }
    if ($null -eq $ageMin) {
        Write-Warning "scheduled task: $TaskName reports result $result but no run time — nothing to judge"
        return 'unknown'
    }

    if ($result -ne 0) {
        # It ran, it finished, and it finished badly. 0x41306 (267014,
        # "terminated by the user or by the stop-if-it-runs-longer-than
        # setting") lands here on purpose: a job that was killed is a job that
        # did not complete.
        Write-Warning "scheduled task: $TaskName FAILED with result $result (0x$('{0:X}' -f $result)); $when"
        return 'down'
    }

    if ($ageMin -gt $MaxAgeMinutes) {
        Write-Warning "scheduled task: $TaskName last SUCCEEDED $ageMin min ago, older than the $MaxAgeMinutes min allowed — the schedule has stopped firing"
        return $StaleState
    }

    Write-Host "scheduled task: $TaskName succeeded; $when"
    return 'up'
})
