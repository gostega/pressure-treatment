#!/usr/bin/env bash
# egress-port.sh — "will the firewall let this host out on this port?"
#
# The question a mail relay asks about 25/tcp, a till asks about 443 to the
# acquirer, and a backup agent asks about whatever its offsite target listens
# on. It is not the same question as "is that service up" — the answer you want
# is about the path OUT, and the difference shows the morning a firewall change
# lands: fourteen services are healthy, and this host cannot reach any of them.
#
#   Demo-seed node: "Egress firewall permits 25/tcp" (Email Flow stop 8)
#                   "Egress firewall permits 443 to acquirer" (Card payment)
#   Schedule:       every 5 min         expect_every: 900
#
# ── What it can conclude ────────────────────────────────────────────────────
#
#   up        the connection established. Packets left this host, crossed the
#             firewall, reached the target and came back. Egress works.
#   down      the SYN went out and nothing at all came back within the timeout.
#             A silently dropped SYN is the signature of a DROP rule, and it is
#             what an application would experience as a hang. See the warning
#             below: this is the one verdict that can be wrong.
#   unknown   the connection was REFUSED or RESET. A RST proves packets crossed
#             in both directions — so egress is working — but a RST is also what
#             a REJECT rule sends, and from here the two are identical. Neither
#             "the firewall blocks" nor "the firewall permits" can be asserted,
#             so nothing is. Declare which you mean with EGRESS_ON_REFUSED.
#   unknown   the name will not resolve, this host has no route out at all, or
#             we have nothing to connect with.
#
# ── The warning, in full, because a red lamp here is expensive ──────────────
#
# **A dead target is silent in exactly the way a DROP rule is silent.** If the
# host you connect to is switched off, this reporter says the firewall is
# blocking you, which is a false statement about the firewall on the node the
# firewall owns. There is no way to tell those apart from one endpoint, and the
# defence is entirely in the choice of target:
#
#   * Pick something that is **always** listening and is not yours to break — a
#     cloud provider's regional endpoint, your own DR site's load balancer, the
#     ISP's SMTP relay. Not a colleague's VM, not a box in the same rack as the
#     thing you are testing egress FOR.
#   * Prefer a target whose own outage would be newsworthy, so that on the day
#     it happens you find out from somewhere other than this lamp.
#   * Write the target into the node's description. Whoever sees the lamp red at
#     03:00 needs to know what was being connected to before they touch the
#     firewall.
#
# `unknown` on a refusal is the conservative half of the same argument, and it
# is why this file is not simply check-tcp-port.sh with a different name — that
# one is about the SERVICE, where a refusal is the service saying no, and this
# one is about the PATH, where a refusal proves the path works. Where you know
# your target always listens, `EGRESS_ON_REFUSED=down` says so in advance, which
# is the operator declaring a rule rather than the reporter inventing one.
#
# ── What it CANNOT conclude ─────────────────────────────────────────────────
#
# **Anything about a different destination on the same port.** Modern egress
# policy is per destination, per port, often per user or per application. A
# green lamp for 443 to one host says nothing about 443 to another.
#
# **Anything about what a proxy did.** If your egress is through an explicit or
# transparent proxy, this connects to the proxy and the proxy connects onward;
# a policy denial arrives as an application-layer error inside a perfectly good
# TCP connection, and reads as `up` here.
#
# **That the payload gets through.** A firewall that permits the handshake and
# then drops on inspection — a DPI rule, a TLS-inspection failure, an SMTP
# proxy that rejects the DATA — is invisible to a check that only connects.
# Where that is the risk, check the protocol (tls-handshake.sh, or a real SMTP
# conversation) rather than the port.
#
# ── Environment ─────────────────────────────────────────────────────────────
#
#   EGRESS_HOST        required   the target, by name or address
#   EGRESS_PORT        required   the TCP port
#   EGRESS_ON_REFUSED  unknown    what a refusal or reset means for THIS node:
#                                 `unknown` (default), `up` or `down`. The three
#                                 are spelled out below. Set it deliberately,
#                                 per node, in advance — that is the point of it
#                                 being a setting rather than a rule this file
#                                 picked for you.
#   EGRESS_TIMEOUT     8          seconds for the connect
#
#   plus the reporter's own SURFACTOR_* variables — see ../CONTRACT.md.
#
# EGRESS_ON_REFUSED is the whole judgement of this file made explicit:
#
#   unknown  (default) we cannot tell a REJECT rule from a stopped listener.
#   down     "my target is always listening, so a RST is my firewall rejecting
#            me." True on a well-chosen target, and a lie on a badly-chosen one.
#   up       "a RST proves my packets crossed the firewall, which is all this
#            node claims." True, and it makes the node green while the service
#            behind it is off — which is fine if the node really is about the
#            path, and a trap if anyone reads it as being about the service.
#
# crontab:
#   */5 * * * * . /etc/surfactor.env && EGRESS_HOST=aspmx.l.google.com EGRESS_PORT=25 \
#       /opt/surfactor/reporters/bash/egress-port.sh || true

set -u
. "$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)/report.sh"

EGRESS_HOST="${EGRESS_HOST:-}"
EGRESS_PORT="${EGRESS_PORT:-}"
EGRESS_ON_REFUSED="${EGRESS_ON_REFUSED:-unknown}"
EGRESS_TIMEOUT="${EGRESS_TIMEOUT:-8}"

_eg_is_address() {
    case "$1" in
        *:*)                         return 0 ;;
        *[!0-9.]*)                   return 1 ;;
        [0-9]*.[0-9]*.[0-9]*.[0-9]*) return 0 ;;
        *)                           return 1 ;;
    esac
}

# The check. Exit 0 up / 1 down / 2 degraded / 3 unknown — nothing else means
# anything, and anything else is treated as `unknown` by report.sh.
check_egress_port() {
    if [ -z "$EGRESS_HOST" ] || [ -z "$EGRESS_PORT" ]; then
        echo "egress-port: EGRESS_HOST and EGRESS_PORT must be set" >&2
        return 3    # could not check: we were not told where to try to go
    fi
    if ! command -v timeout >/dev/null 2>&1; then
        echo "egress-port: no timeout(1); refusing to hang" >&2
        return 3    # could not check: no way to bound the attempt
    fi

    local refused_code
    case "$EGRESS_ON_REFUSED" in
        unknown) refused_code=3 ;;
        up)      refused_code=0 ;;
        down)    refused_code=1 ;;
        *) echo "egress-port: EGRESS_ON_REFUSED must be unknown|up|down, not '$EGRESS_ON_REFUSED'" >&2
           return 3 ;;   # could not check: we do not know what the lamp means
    esac

    # RESOLVE FIRST, as its own explicit step — the task the whole directory
    # keeps learning. A name that will not resolve is a question we never asked,
    # and a resolver that is merely SLOW makes the connect hang with no error
    # text to classify afterwards. Explicitly required by this node's contract:
    # cannot resolve -> unknown, never down.
    if ! _eg_is_address "$EGRESS_HOST" && command -v getent >/dev/null 2>&1; then
        local grc=0
        timeout "$EGRESS_TIMEOUT" getent hosts "$EGRESS_HOST" >/dev/null 2>&1 || grc=$?
        if [ "$grc" -ne 0 ]; then
            echo "egress-port: cannot resolve $EGRESS_HOST (getent exit $grc) — we never tried to leave" >&2
            return 3
        fi
    fi

    local err rc=0
    err=$(timeout "$EGRESS_TIMEOUT" bash -c \
              "exec 3<>/dev/tcp/$EGRESS_HOST/$EGRESS_PORT" 2>&1) || rc=$?
    if [ "$rc" -eq 0 ]; then
        echo "egress-port: connected to $EGRESS_HOST:$EGRESS_PORT — egress on $EGRESS_PORT/tcp works from this host"
        return 0
    fi

    case "$err" in
        *"No route to host"*|*"Network is unreachable"*|*"Network unreachable"*)
            # Our own kernel refused to transmit. The packet never reached the
            # firewall, so we learned nothing about it.
            echo "egress-port: no route from this host to $EGRESS_HOST — the packet never left (our routing, not the firewall)" >&2
            return 3 ;;
        *"Connection refused"*|*"Connection reset"*)
            echo "egress-port: $EGRESS_HOST:$EGRESS_PORT RESET the connection — packets crossed, but a REJECT rule and a stopped listener look identical (EGRESS_ON_REFUSED=$EGRESS_ON_REFUSED)" >&2
            return "$refused_code" ;;
    esac

    if [ "$rc" -eq 124 ]; then
        echo "egress-port: nothing came back from $EGRESS_HOST:$EGRESS_PORT in ${EGRESS_TIMEOUT}s — a silently dropped SYN is what a DROP rule looks like" >&2
        return 1    # down: we asked, and nothing answered
    fi
    echo "egress-port: no verdict (exit $rc): $(echo "$err" | tr '\n' ' ' | cut -c1-120)" >&2
    return 3        # could not check: an error we cannot attribute is not a verdict
}

surfactor_check check_egress_port
