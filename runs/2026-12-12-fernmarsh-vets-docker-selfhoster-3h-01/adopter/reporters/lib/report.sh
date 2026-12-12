#!/usr/bin/env bash
# report.sh — the shared surfactor reporter for bash reporters.
#
# Source it from a scenario reporter, or run it with a check command as arguments.
# Either way it does one thing: run a check, map its exit code to a state, and
# PATCH that state to surfactor. See ../CONTRACT.md — the rule that matters is
# that a check which could NOT RUN reports `unknown`, never `down`.
#
#   Sourced:
#       . "$(dirname "$0")/report.sh"
#       my_check() { ...; }            # exit 0 up / 1 down / 2 degraded / 3 unknown
#       surfactor_check my_check
#
#   Run directly:
#       SURFACTOR_URL=http://surfactor:9090 SURFACTOR_NODE=17 \
#           ./report.sh /usr/local/bin/check-smtp.sh mail01 587
#
# Environment (never put a token on the command line — CONTRACT.md §Secrets):
#   SURFACTOR_URL          base URL, e.g. http://surfactor.internal:9090
#   SURFACTOR_NODE         the node id (the Nodes page shows it as #14)
#   SURFACTOR_WRITE_TOKEN  optional; sent as Authorization: Bearer
#   SURFACTOR_REPORTED_BY  optional; defaults to the short host name
#   SURFACTOR_TIMEOUT      seconds to wait on surfactor itself (default 5)
#   SURFACTOR_CHECK_TIMEOUT seconds to allow the check (default 20, 0 disables)
#
# Requires: bash 4+, curl. Nothing else.

# States, and the exit codes that mean them. One table, both directions.
SURFACTOR_UP=0
SURFACTOR_DOWN=1
SURFACTOR_DEGRADED=2
SURFACTOR_UNKNOWN=3

# surfactor_state_for_exit CODE -> prints up|down|degraded|unknown
#
# Anything outside 0..3 is a check that did not reach a verdict — 127 (command
# not found), 126 (not executable), 124 (timed out), 128+n (killed by a signal),
# or a check that simply returns something else. All of them are `unknown`. This
# is the no-false-positives rule in four lines: only a check that ran and failed
# can say `down`.
surfactor_state_for_exit() {
    case "$1" in
        0) printf 'up' ;;
        1) printf 'down' ;;
        2) printf 'degraded' ;;
        *) printf 'unknown' ;;
    esac
}

# surfactor_report STATE [REASON]
#
# Sends one report. Returns 0 if surfactor accepted it, 1 otherwise — and a
# failure here is logged and otherwise ignored by callers, because a board we
# cannot reach must never fail the job that was reporting to it.
surfactor_report() {
    local state="$1" reason="${2:-}"
    local url="${SURFACTOR_URL:-}" node="${SURFACTOR_NODE:-}"
    local by="${SURFACTOR_REPORTED_BY:-$(hostname -s 2>/dev/null || hostname)}"
    local timeout="${SURFACTOR_TIMEOUT:-5}"

    if [ -z "$url" ] || [ -z "$node" ]; then
        echo "surfactor: SURFACTOR_URL and SURFACTOR_NODE must be set" >&2
        return 1
    fi

    local -a args=(-sS -m "$timeout" -o /dev/null -w '%{http_code}'
                   -X PATCH -H "X-Reported-By: $by")
    # The token goes in a header from the environment and is never echoed. curl
    # arguments are visible in `ps`, so this is the one place it may appear —
    # and only for the lifetime of the call.
    [ -n "${SURFACTOR_WRITE_TOKEN:-}" ] &&
        args+=(-H "Authorization: Bearer $SURFACTOR_WRITE_TOKEN")

    local code
    if ! code=$(curl "${args[@]}" "${url%/}/api/nodes/$node/$state" 2>&1); then
        echo "surfactor: unreachable (${code:-no answer}); not failing the job" >&2
        return 1
    fi
    if [ "$code" != "200" ] && [ "$code" != "204" ]; then
        echo "surfactor: node $node -> $state refused with HTTP $code" >&2
        return 1
    fi
    echo "surfactor: node $node -> $state${reason:+ ($reason)}"
    return 0
}

# surfactor_check CHECK [ARGS...]
#
# The whole reporter in one call: run CHECK (a shell function or an executable),
# map its exit code, report, and return that same code so the scheduler's
# "last run result" says what the check said. A check that cannot be run at all
# — missing binary, not executable, over its time budget — reports `unknown`.
surfactor_check() {
    if [ "$#" -eq 0 ]; then
        echo "surfactor: surfactor_check needs a check command" >&2
        surfactor_report unknown "no check given"
        return "$SURFACTOR_UNKNOWN"
    fi

    local budget="${SURFACTOR_CHECK_TIMEOUT:-20}" code=0
    if [ "$budget" != "0" ] && command -v timeout >/dev/null 2>&1 &&
       ! declare -F "$1" >/dev/null 2>&1; then
        # `timeout` needs a real command; a shell function is run in-process and
        # is expected to bound itself (the worked example does).
        timeout "$budget" "$@" || code=$?
    else
        "$@" || code=$?
    fi

    local state
    state=$(surfactor_state_for_exit "$code")
    surfactor_report "$state" "exit $code" || true
    return "$code"
}

# Run directly (not sourced) with a check command: be the reporter.
if [ "${BASH_SOURCE[0]}" = "$0" ]; then
    surfactor_check "$@"
    exit $?
fi
