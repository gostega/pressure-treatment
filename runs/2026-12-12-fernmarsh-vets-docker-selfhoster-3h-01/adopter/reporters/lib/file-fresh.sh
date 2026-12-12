#!/usr/bin/env bash
# file-fresh.sh — "did the thing that writes this file actually run?"
#
# The canary for every job whose only observable output is a file: a backup set,
# a database dump, an export, a report, a replication marker. Nothing else in
# this directory can see those — surfactor owns no probes, and the job itself
# will not tell you when it silently stopped running six weeks ago.
#
#   Demo-seed node: "Last job completed" (Backups)
#                   "Offsite sync current" (Backups)
#   Schedule:       match the job, not the clock — see below
#
# ── What it can conclude ────────────────────────────────────────────────────
#
#   up        the file exists and its mtime is inside FRESH_MAX_AGE.
#   degraded  it is older than FRESH_MAX_AGE but inside FRESH_STALE_AGE. One
#             run has been missed and the next one may well be fine. Asserted
#             here, from thresholds this reporter owns — surfactor holds none
#             and would never derive amber (ADR 0009).
#   down      older than FRESH_STALE_AGE, or (with FRESH_MIN_BYTES) present and
#             too small to be a real one. The job has stopped producing what it
#             is for. **This is the one place in this directory where the
#             absence of something is a legitimate red lamp**, and it is
#             legitimate because YOU declared the deadline: a backup that did
#             not run is a backup that did not happen, and you said how long
#             "did not run" takes. Read that alongside CONTRACT.md's dead man's
#             switch, which is the same argument made on the server.
#   down      the file does not exist, when FRESH_MISSING=down (the default for
#             a path you named deliberately).
#   unknown   the DIRECTORY is unreadable or not mounted; permission denied; we
#             cannot stat what we were pointed at. Not being able to look is not
#             evidence of anything — an unmounted backup volume says nothing
#             about whether last night's backup ran.
#
# ── Set the thresholds from the job's schedule, not from a feeling ──────────
#
# FRESH_MAX_AGE is "how long after the job should have finished do I start
# caring", and it must clear the job's own runtime plus its variance. A nightly
# backup that starts at 02:00 and takes up to three hours wants 93600 (26 h),
# not 86400 — the same arithmetic as `expect_every` in CONTRACT.md, and for the
# same reason: too tight and the lamp goes amber every time the job runs long.
#
# FRESH_STALE_AGE is "at this point somebody must look at it", and the gap
# between the two is your grace for one missed run.
#
# ── What it CANNOT conclude ─────────────────────────────────────────────────
#
# **That the backup is any good.** An mtime says a file was written. It says
# nothing about whether it can be restored, whether it covers what it should, or
# whether it is a 40-byte error page with a recent timestamp. FRESH_MIN_BYTES
# catches the crudest form of that and no more. A restore test is the only thing
# that answers the real question, and it is a different node.
#
# **That the job SUCCEEDED.** Plenty of jobs touch their output before they
# fail, and some write a partial file and stop. Where the job can tell you, have
# it report directly (that is what a reporter is), and use this only where you do
# not control the job.
#
# **Anything about a file it cannot see.** Run this where the file is. Checking
# a network share adds the share's availability to the claim, so a mount that
# drops turns a healthy backup amber — hence `unknown` for an unreadable
# directory, which at least names the right problem.
#
# ── Environment ─────────────────────────────────────────────────────────────
#
#   FRESH_PATH        required   the file, or a glob (quote it) whose NEWEST
#                                match is used — `/backups/nightly-*.tar.zst`
#   FRESH_MAX_AGE     3600       seconds; older than this is degraded
#   FRESH_STALE_AGE   2×MAX_AGE  seconds; older than this is down
#   FRESH_MIN_BYTES   0          smaller than this is down (0 disables)
#   FRESH_MISSING     down       what a missing file means: `down` or `unknown`.
#                                `unknown` is right where the file legitimately
#                                may not exist yet — a first run, a new host.
#
#   plus the reporter's own SURFACTOR_* variables — see ../CONTRACT.md.
#
# crontab:
#   17 * * * * . /etc/surfactor.env && FRESH_PATH='/backups/nightly-*.tar.zst' \
#       FRESH_MAX_AGE=93600 FRESH_STALE_AGE=180000 \
#       /opt/surfactor/reporters/bash/file-fresh.sh || true

set -u
. "$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)/report.sh"

FRESH_PATH="${FRESH_PATH:-}"
FRESH_MAX_AGE="${FRESH_MAX_AGE:-3600}"
FRESH_STALE_AGE="${FRESH_STALE_AGE:-}"
FRESH_MIN_BYTES="${FRESH_MIN_BYTES:-0}"
FRESH_MISSING="${FRESH_MISSING:-down}"

# The check. Exit 0 up / 1 down / 2 degraded / 3 unknown — nothing else means
# anything, and anything else is treated as `unknown` by report.sh.
check_file_fresh() {
    if [ -z "$FRESH_PATH" ]; then
        echo "file-fresh: FRESH_PATH must be set" >&2
        return 3    # could not check: we were not told what to look at
    fi
    case "$FRESH_MISSING" in
        down|unknown) : ;;
        *) echo "file-fresh: FRESH_MISSING must be 'down' or 'unknown', not '$FRESH_MISSING'" >&2
           return 3 ;;
    esac
    local stale="${FRESH_STALE_AGE:-$((FRESH_MAX_AGE * 2))}"

    # The DIRECTORY first, and separately. An unreadable or unmounted directory
    # is us being unable to look, and it must never read as "the file is gone" —
    # a backup volume that failed to mount says nothing whatever about whether
    # last night's backup ran.
    local dir
    dir=$(dirname -- "$FRESH_PATH")
    if [ ! -d "$dir" ]; then
        echo "file-fresh: $dir is not a directory (unmounted?) — we cannot look, so we have no opinion" >&2
        return 3
    fi
    if [ ! -r "$dir" ] || [ ! -x "$dir" ]; then
        echo "file-fresh: $dir is not readable by $(id -un) — we cannot look" >&2
        return 3
    fi

    # Newest match. Unquoted on purpose: FRESH_PATH may be a glob, and the
    # newest of a rotating set is the one that matters.
    local newest="" f
    # shellcheck disable=SC2086
    for f in $FRESH_PATH; do
        [ -e "$f" ] || continue
        if [ -z "$newest" ] || [ "$f" -nt "$newest" ]; then newest="$f"; fi
    done

    if [ -z "$newest" ]; then
        if [ "$FRESH_MISSING" = "unknown" ]; then
            echo "file-fresh: nothing matches $FRESH_PATH yet (FRESH_MISSING=unknown)" >&2
            return 3
        fi
        # The directory is readable and the file we were told would be there is
        # not. That is the job's output missing, which is the whole point.
        echo "file-fresh: nothing matches $FRESH_PATH — the job's output is not there" >&2
        return 1
    fi
    if [ ! -r "$newest" ]; then
        echo "file-fresh: $newest exists but is not readable by $(id -un)" >&2
        return 3    # could not check: we can see it and cannot measure it
    fi

    local mtime size now age
    mtime=$(stat -c %Y -- "$newest" 2>/dev/null) ||
        mtime=$(stat -f %m -- "$newest" 2>/dev/null) || {
            echo "file-fresh: cannot stat $newest with this stat(1)" >&2
            return 3
        }
    size=$(stat -c %s -- "$newest" 2>/dev/null) ||
        size=$(stat -f %z -- "$newest" 2>/dev/null) || size=""
    now=$(date -u +%s)
    age=$(( now - mtime ))

    local human="${age}s"
    [ "$age" -ge 3600 ] && human="$(( age / 3600 ))h$(( (age % 3600) / 60 ))m"

    if [ "$FRESH_MIN_BYTES" -gt 0 ] && [ -n "$size" ] && [ "$size" -lt "$FRESH_MIN_BYTES" ]; then
        echo "file-fresh: $newest is ${size}B, under the ${FRESH_MIN_BYTES}B floor — written, but not with anything" >&2
        return 1
    fi

    if [ "$age" -gt "$stale" ]; then
        echo "file-fresh: $newest is ${human} old, past the ${stale}s deadline you set" >&2
        return 1    # down: the job has stopped, and you said how long that takes
    fi
    if [ "$age" -gt "$FRESH_MAX_AGE" ]; then
        echo "file-fresh: $newest is ${human} old, over ${FRESH_MAX_AGE}s — one run looks missed" >&2
        return 2    # degraded: asserted here, from thresholds this file owns
    fi
    echo "file-fresh: $newest is ${human} old${size:+, ${size}B}"
    return 0
}

surfactor_check check_file_fresh
