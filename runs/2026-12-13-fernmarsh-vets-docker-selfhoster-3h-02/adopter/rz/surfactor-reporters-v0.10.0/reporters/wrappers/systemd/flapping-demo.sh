#!/usr/bin/env bash
# flapping-demo.sh — a check that alternates on purpose, for demonstrations.
#
# **This is not a reporter and it is not an example of one.** It checks nothing.
# It exists so that a demo board has one lamp that visibly moves while somebody
# is looking at it — proving the SSE stream, the re-sort, the tab title and the
# rollup are live — without anybody having to break a real service to make a
# screenshot.
#
# It alternates `up` and `degraded`, never `down`, and that is deliberate:
#   * `degraded` on a path shows the rollup working (any child degraded and no
#     child down -> the path is degraded) without hiding the stops behind it,
#     which is what a `down` would do (a path is shadowed past its first break).
#   * a fake `down` on a demo board is a fake red lamp, and a product whose one
#     promise is "if it says down, it is really down" should not ship a script
#     whose job is to lie about that. Somebody will point it at a real node.
#
# Point it at a node NOBODY relies on, and put "demo — flaps on purpose" in that
# node's description. A flapping node is also how surfactor's **contested**
# marker gets tested by accident, so if the node shows ⇄ you have two of these
# running.
#
#   Schedule:  every 2 min          expect_every: 360
#
# The state comes from the clock rather than from a counter in a file, so it is
# the same on every host, needs no state directory, and cannot get stuck.
#
# Environment: the reporter's own SURFACTOR_* variables, and nothing else.

set -u

# Every reporter in reporters/bash sources `./report.sh` beside itself. This one
# is not in that directory, and it is INSTALLED into a different shape again
# (install.sh copies bash/ and this file into siblings under
# ~/.local/share/surfactor-reporters/), so a single relative path is right in one
# layout and wrong in the other. It was `../../bash/report.sh` for exactly one
# run: correct from the repo, and pointing at ~/.local/share/bash once installed.
# Nothing was wrong with either half — the composition was.
_flap_here=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)
for _flap_candidate in \
        "${SURFACTOR_REPORT_LIB:-}" \
        "$_flap_here/../bash/report.sh" \
        "$_flap_here/../../bash/report.sh"; do
    if [ -n "$_flap_candidate" ] && [ -r "$_flap_candidate" ]; then
        # shellcheck source=/dev/null
        . "$_flap_candidate"
        _flap_found=1
        break
    fi
done
if [ -z "${_flap_found:-}" ]; then
    echo "flapping-demo: cannot find report.sh — set SURFACTOR_REPORT_LIB to its path" >&2
    exit 3
fi

# FLAP_PERIOD is the number of minutes in one half of the cycle: with a 2-minute
# timer and a period of 2 you get up, up, degraded, degraded, up… — long enough
# that a person watching sees a change rather than a strobe.
FLAP_PERIOD="${FLAP_PERIOD:-2}"

check_flapping_demo() {
    local minutes half
    minutes=$(( $(date -u +%s) / 60 ))
    half=$(( (minutes / FLAP_PERIOD) % 2 ))
    if [ "$half" -eq 0 ]; then
        echo "flapping-demo: up (this check is a demonstration and inspects nothing)"
        return 0
    fi
    echo "flapping-demo: degraded (this check is a demonstration and inspects nothing)" >&2
    return 2
}

surfactor_check check_flapping_demo
