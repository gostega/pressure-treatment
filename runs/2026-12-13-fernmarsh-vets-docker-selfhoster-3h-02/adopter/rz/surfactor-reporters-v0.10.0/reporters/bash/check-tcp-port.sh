#!/usr/bin/env bash
# check-tcp-port.sh — "is this TCP port accepting connections?"
#
# The smallest complete surfactor reporter, and the pattern every other one in
# reporters/ follows: a check function that reaches a verdict, and report.sh to
# turn that verdict into a state.
#
#   Demo-seed node: "TCP 587 accepting" (Email Flow, stop 5)
#   Schedule:       every 60 s          expect_every: 180
#
# Usage:
#   SURFACTOR_URL=http://surfactor.internal:9090 SURFACTOR_NODE=17 \
#     ./check-tcp-port.sh mail01 587
#
# crontab (the token comes from a root-owned env file, never from this line):
#   * * * * * . /etc/surfactor.env && /opt/surfactor/reporters/bash/check-tcp-port.sh mail01 587 || true
#
# systemd: pair check-tcp-port.service (EnvironmentFile=/etc/surfactor.env) with
# a timer on OnUnitActiveSec=60. See ../wrappers/.

set -u
. "$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)/report.sh"

HOST="${1:-}"
PORT="${2:-}"
CONNECT_TIMEOUT="${CONNECT_TIMEOUT:-5}"

# _ctp_is_address HOST — true for a literal IPv4 or IPv6 address, which needs
# no resolver and must not be failed for the lack of one. Deliberately loose:
# it only has to separate "this is a name" from "this is an address".
_ctp_is_address() {
    case "$1" in
        *:*)                                  return 0 ;;   # IPv6 literal
        *[!0-9.]*)                            return 1 ;;   # has a letter
        [0-9]*.[0-9]*.[0-9]*.[0-9]*)          return 0 ;;   # dotted quad
        *)                                    return 1 ;;
    esac
}

# The check. Exit 0 up / 1 down / 2 degraded / 3 unknown — nothing else means
# anything, and anything else is treated as `unknown` by report.sh.
#
# The distinction this file exists to show: a refused or unanswered connection
# is `down` (we asked, and the answer was no); being unable to ASK — no host
# given, no /dev/tcp in this shell — is `unknown`. Reporting `down` because our
# own probe was broken is the one thing surfactor's promise cannot survive.
check_tcp_port() {
    if [ -z "$HOST" ] || [ -z "$PORT" ]; then
        echo "check-tcp-port: usage: $0 HOST PORT" >&2
        return 3    # could not check: we were not told what to check
    fi
    if ! command -v timeout >/dev/null 2>&1; then
        echo "check-tcp-port: no timeout(1); refusing to hang" >&2
        return 3    # could not check: no way to bound the attempt
    fi

    # RESOLVE FIRST, as its own step. This is the whole correctness of the
    # file, and it is not optional.
    #
    # `exec 3<>/dev/tcp/HOST/PORT` fails identically — one non-zero exit —
    # whether the port refused or the name never resolved, so a check written
    # the obvious way reports `down` for a service that is perfectly healthy
    # behind a broken resolver. That is the false positive the header above
    # promises not to make, and until 2026-09-07 this file made it: the
    # comment was right and the code did not implement it.
    #
    # Found by reporters/lab. With the lab's dnsmasq stopped, this reporter said
    # `down` for a mail server that was up, while the Python reporter beside it
    # said `unknown` from the same probe container in the same second.
    #
    # Classifying the error message does NOT work, which is why this costs a
    # whole extra lookup: with the resolver gone, getaddrinfo does not fail,
    # it HANGS, so bash is killed by timeout(1) having printed nothing at all.
    # No message to match, exit 124 — indistinguishable from a filtered port.
    if ! _ctp_is_address "$HOST" && command -v getent >/dev/null 2>&1; then
        local grc=0
        timeout "$CONNECT_TIMEOUT" getent hosts "$HOST" >/dev/null 2>&1 || grc=$?
        if [ "$grc" -ne 0 ]; then
            # 2 is getent's "no such key"; 124 is the resolver hanging;
            # anything else is the resolver misbehaving. None of them tell us
            # anything about the service, so none of them may say `down`.
            echo "check-tcp-port: cannot resolve $HOST (getent exit $grc)" >&2
            return 3
        fi
    fi

    if timeout "$CONNECT_TIMEOUT" bash -c "exec 3<>/dev/tcp/$HOST/$PORT" 2>/dev/null; then
        return 0    # up: it accepted
    fi

    # A name we resolved, or an address that needed no resolving, that then
    # refused, reset or never answered. That is a check that ran.
    return 1
}

surfactor_check check_tcp_port
