<#
.SYNOPSIS
    "Has this volume got room left?" — free space as a percentage AND in
    gigabytes, against two thresholds each.

.DESCRIPTION
    One of the few checks where `degraded` is genuinely the right answer rather
    than a hedge: CONTRACT.md names "disk nearly full" as the shape of the
    early sign of a failure you expect to develop. A volume at 12% has not
    failed; a volume at 1% is about to take the application with it, and the
    difference is worth two colours.

    Both measures are applied and the worse one wins:

        free% > -WarnPercent  AND  free GB > -WarnGb        up
        free% <= -WarnPercent  OR  free GB <= -WarnGb       degraded
        free% <= -CritPercent  OR  free GB <= -CritGb       down

    They are both there because either alone lies at one end of the range. 8% of
    a 12 TB archive volume is a terabyte — plenty, and a percentage-only check
    calls it amber every day until nobody looks. 20 GB free on a 40 TB volume is
    50 GB from an outage, and a percentage-only check says 0.05% too late to be
    read as anything but noise. Whichever measure is unhappier is the answer.

    **Full is red, and it is earned.** The node's claim is *this volume has
    headroom*; the check ran, read the number, and the claim is false. That is a
    check that ran and failed, which is what CONTRACT.md's `down` means — not a
    prediction of an outage, a measurement of one.

        Demo-seed node: "Data volume has headroom" (File shares, stop 6 —
                        seeded DEGRADED, which is this reporter's amber case)
        Schedule:       every 5 min          expect_every: 900

    WHAT IT CANNOT CONCLUDE:

    * **How fast it is filling.** A volume at 30% and falling 5% an hour is a
      worse position than one that has sat at 11% for two years, and this
      reporter cannot tell them apart — it holds one sample. Surfactor holds no
      thresholds and derives no trends either (ADR 0009), so if rate matters,
      the check that knows the rate is yours to write, and it may assert
      `degraded` on that basis.
    * **That the space is usable.** Free space on a volume whose quota is
      exhausted, whose ACLs stop the writing account, or whose shadow-copy area
      is full is free space nothing can use. This reads the volume, not the
      write.
    * **Anything about a volume it cannot find.** A drive letter that is not
      mounted, a label that changed, a mount point removed — all `unknown`,
      never `down`. A missing volume is very often a check pointed at the wrong
      name, and the shape of that mistake must never be a red lamp (spec §0).
      When the volume genuinely disappearing IS the failure you are watching for,
      give it a node of its own and say so with the dead man's switch rather
      than reading it out of this reporter's silence.

    Prefers Get-Volume (Windows 8 / Server 2012 and later) and falls back to
    Win32_LogicalDisk over CIM, which is present on Server Core and on 2008 R2 —
    the boxes most likely to be the ones quietly filling up.

.EXAMPLE
    $env:SURFACTOR_URL = 'http://surfactor.internal:9090'
    $env:SURFACTOR_NODE = '28'
    .\Check-DiskHeadroom.ps1 -DriveLetter D -WarnPercent 15 -CritPercent 5

.EXAMPLE
    Register it, reading the token from the task account's environment and never
    from the command line:

    schtasks /Create /SC MINUTE /MO 5 /RU SYSTEM /TN "surfactor D: headroom" /TR `
      "powershell -NoProfile -ExecutionPolicy Bypass -File C:\ops\surfactor\Check-DiskHeadroom.ps1"

.NOTES
    Environment (parameters default to these, so the scheduled task carries no
    arguments — see ../CONTRACT.md §Secrets):

        DISK_DRIVE          the drive letter to read      default C
        DISK_WARN_PERCENT   free % that means degraded    default 15
        DISK_CRIT_PERCENT   free % that means down        default 5
        DISK_WARN_GB        free GB that means degraded   default 20
        DISK_CRIT_GB        free GB that means down       default 5
#>

[CmdletBinding()]
param(
    [string]$DriveLetter = $(if ($env:DISK_DRIVE) { $env:DISK_DRIVE } else { 'C' }),
    [double]$WarnPercent = $(if ($env:DISK_WARN_PERCENT) { [double]$env:DISK_WARN_PERCENT } else { 15 }),
    [double]$CritPercent = $(if ($env:DISK_CRIT_PERCENT) { [double]$env:DISK_CRIT_PERCENT } else { 5 }),
    [double]$WarnGb = $(if ($env:DISK_WARN_GB) { [double]$env:DISK_WARN_GB } else { 20 }),
    [double]$CritGb = $(if ($env:DISK_CRIT_GB) { [double]$env:DISK_CRIT_GB } else { 5 })
)

. "$PSScriptRoot\Report-Surfactor.ps1"

exit (Invoke-SurfactorCheck {
    $letter = ([string]$DriveLetter).Trim().TrimEnd(':', '\').ToUpperInvariant()
    if ($letter.Length -ne 1) {
        Write-Warning "disk: '$DriveLetter' is not a drive letter"
        return 'unknown'
    }

    $freeBytes = $null
    $sizeBytes = $null

    if (Get-Command Get-Volume -ErrorAction SilentlyContinue) {
        try {
            # -ErrorAction Stop matters: a drive letter that is not mounted
            # otherwise returns $null, and $null read as "no free space" would
            # be a red lamp for a volume nobody has.
            $vol = Get-Volume -DriveLetter $letter -ErrorAction Stop
            $freeBytes = [double]$vol.SizeRemaining
            $sizeBytes = [double]$vol.Size
        } catch {
            Write-Warning "disk: Get-Volume could not read ${letter}: ($($_.Exception.Message)) — trying CIM"
        }
    }

    if ($null -eq $sizeBytes -or $sizeBytes -le 0) {
        try {
            $ld = Get-CimInstance -ClassName Win32_LogicalDisk -Filter "DeviceID='${letter}:'" -ErrorAction Stop
            if ($ld) {
                $freeBytes = [double]$ld.FreeSpace
                $sizeBytes = [double]$ld.Size
            }
        } catch {
            Write-Warning "disk: CIM could not read ${letter}: ($($_.Exception.Message))"
        }
    }

    if ($null -eq $sizeBytes -or $sizeBytes -le 0) {
        Write-Warning "disk: no volume ${letter}: on $env:COMPUTERNAME — a volume we cannot find says nothing about headroom"
        return 'unknown'
    }

    $freeGb = [math]::Round($freeBytes / 1GB, 1)
    $sizeGb = [math]::Round($sizeBytes / 1GB, 1)
    $freePct = [math]::Round(100 * $freeBytes / $sizeBytes, 1)
    $where = "${letter}: $freeGb GB free of $sizeGb GB ($freePct%)"

    if ($freePct -le $CritPercent -or $freeGb -le $CritGb) {
        Write-Warning "disk: OUT OF ROOM — $where (limits ${CritPercent}% / ${CritGb} GB)"
        return 'down'
    }
    if ($freePct -le $WarnPercent -or $freeGb -le $WarnGb) {
        Write-Warning "disk: running low — $where (limits ${WarnPercent}% / ${WarnGb} GB)"
        return 'degraded'
    }

    Write-Host "disk: $where"
    return 'up'
})
