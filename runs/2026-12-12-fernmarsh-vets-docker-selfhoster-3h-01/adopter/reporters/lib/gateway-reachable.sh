#!/usr/bin/env bash
# gateway-reachable.sh — "can this host reach its next hop?"
#
# The stop every other stop sits behind. A workstation whose default gateway has
# gone is a workstation for which every remote service is down, and none of
# those services has anything wrong with it — so this node is what stops a
# board painting fifteen healthy servers red for one dead router.
#
#   Demo-seed node: "Core router reachable" (Email Flow stop 7)
#                   "IPv4 route to internal resolver" / "…to submission host"
#   Schedule:       every 60 s          expect_every: 180
#
# ── What it can conclude ────────────────────────────────────────────────────
#
#   up        the gateway answered — an ICMP echo reply, or (with GATEWAY_PORT
#             set) a TCP connection, or a TCP RESET. A reset is an answer: the
#             gateway's own stack built and sent that packet, which is proof it
#             is alive and routing to us.
#   down      the gateway is silent: no echo reply, and no answer on the TCP
#             port if one was given. Our packets left this host and nothing
#             came back.
#   unknown   this host has NO ROUTE to send on — no default gateway in the
#             table, or the kernel answered "network is unreachable" before a
#             packet ever left. That is a fault in THIS host's networking, not
#             evidence about the router.
#   unknown   no ping(1), no timeout(1), or ICMP sockets are not permitted to
#             this user.
#
# ── The distinction the lab found, and why it costs a whole branch ──────────
#
# reporters/lab caught two shipped TCP reporters disagreeing about
# `EHOSTUNREACH` — one said `down`, one said `unknown` — from the same
# container in the same second. For a *service* on another network that is
# arguable. For the next hop it is not, and this file takes the strict side:
#
#   "No route to host" / "Network is unreachable" from our own kernel means the
#   packet was never transmitted. The interface is down, or has no address, or
#   the routing table is empty. We learned nothing whatever about the router,
#   and a red lamp on the ROUTER node would be blaming someone else's equipment
#   for our own dead NIC.
#
# A dropped packet is different: it was sent, and nothing came back. That is the
# router failing to do the one thing the node claims it does. `down`.
#
# ── What it CANNOT conclude, and the one way to make it lie ─────────────────
#
# **Some gateways do not answer ICMP.** A router with echo replies disabled, or
# rate-limiting them under load, is silent to this check while forwarding
# perfectly — and this reporter would call that `down` for ever. That is the one
# false positive it can produce, and the defence is procedural rather than
# clever: **set GATEWAY_PORT** to something the gateway itself listens on (443
# for its management page, 22, 179 for a BGP speaker) so the check has a second
# way to ask, and **confirm the very first run says `up`** before you trust the
# node. A check that has never been seen green is a check nobody has verified.
#
# It also proves nothing beyond the first hop — not that the router forwards,
# not that its uplink is alive, not that NAT works. Those are their own stops
# ("Upstream ISP link", "Egress firewall permits …") and want their own nodes.
# And it says nothing about a redundant pair: two gateways in HA means two
# nodes, because "one of the pair is dead" is invisible from a client that is
# using the other one.
#
# ── Environment ─────────────────────────────────────────────────────────────
#
#   GATEWAY        auto       address to test. Unset means "read this host's
#                             default gateway from the routing table", which
#                             is what you want on a laptop and NOT what you
#                             want on a server whose node names one router —
#                             name it explicitly there, so the node keeps
#                             meaning the same machine after a DHCP change.
#   GATEWAY_PORT   unset      a TCP port on the gateway, tried when ICMP is
#                             silent. Strongly recommended — see above.
#   GATEWAY_COUNT  3          echo requests
#   GATEWAY_TIMEOUT 5         seconds for the whole ping, and for the TCP try
#   PING_BIN       ping       path, for a cron PATH that has none
#
#   plus the reporter's own SURFACTOR_* variables — see ../CONTRACT.md.
#
# crontab:
#   * * * * * . /etc/surfactor.env && GATEWAY=10.0.0.1 GATEWAY_PORT=443 \
#       /opt/surfactor/reporters/bash/gateway-reachable.sh || true

set -u
. "$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)/report.sh"

GATEWAY="${GATEWAY:-}"
GATEWAY_PORT="${GATEWAY_PORT:-}"
GATEWAY_COUNT="${GATEWAY_COUNT:-3}"
GATEWAY_TIMEOUT="${GATEWAY_TIMEOUT:-5}"
PING_BIN="${PING_BIN:-ping}"

# _gw_default — print this host's default gateway, or nothing.
# `ip route` first (Linux), then `route -n get default` (BSD and macOS).
_gw_default() {
    local gw=""
    if command -v ip >/dev/null 2>&1; then
        gw=$(ip -4 route show default 2>/dev/null | awk '/default via/ {print $3; exit}')
    fi
    if [ -z "$gw" ] && command -v route >/dev/null 2>&1; then
        gw=$(route -n get default 2>/dev/null | awk '/gateway:/ {print $2; exit}')
    fi
    printf '%s' "$gw"
}

# _gw_tcp ADDR PORT — 0 connected, 1 refused/reset (an answer!), 2 silent,
# 3 no route out of this box.
#
# bash's /dev/tcp cannot tell those apart on its own, so the error text is what
# separates them. That is safe HERE and is not safe for a name, because a name
# needs a resolver that can hang before printing anything — this function is
# only ever given an address.
_gw_tcp() {
    local addr="$1" port="$2" err rc=0
    err=$(timeout "$GATEWAY_TIMEOUT" bash -c "exec 3<>/dev/tcp/$addr/$port" 2>&1) || rc=$?
    [ "$rc" -eq 0 ] && return 0
    case "$err" in
        *"No route to host"*|*"Network is unreachable"*|*"Network unreachable"*) return 3 ;;
        *"Connection refused"*|*"Connection reset"*) return 1 ;;
    esac
    return 2    # killed by timeout, or an error with no text we recognise
}

# The check. Exit 0 up / 1 down / 2 degraded / 3 unknown — nothing else means
# anything, and anything else is treated as `unknown` by report.sh.
check_gateway_reachable() {
    if ! command -v timeout >/dev/null 2>&1; then
        echo "gateway-reachable: no timeout(1); refusing to hang" >&2
        return 3    # could not check: no way to bound the attempt
    fi

    local gw="$GATEWAY"
    if [ -z "$gw" ]; then
        gw=$(_gw_default)
        if [ -z "$gw" ]; then
            # No default route at all. This host cannot send anywhere, which is
            # a statement about this host and about nothing else.
            echo "gateway-reachable: this host has no default gateway in its routing table" >&2
            return 3
        fi
        echo "gateway-reachable: no GATEWAY set; using this host's default route via $gw" >&2
    fi

    if ! command -v "$PING_BIN" >/dev/null 2>&1; then
        # No ping. If we were given a TCP port we can still ask; otherwise we
        # have no way to reach a verdict.
        if [ -z "$GATEWAY_PORT" ]; then
            echo "gateway-reachable: no ping(1) and no GATEWAY_PORT — nothing to ask with" >&2
            return 3
        fi
    else
        local out rc=0
        out=$(timeout "$GATEWAY_TIMEOUT" "$PING_BIN" -n -c "$GATEWAY_COUNT" \
                  -w "$GATEWAY_TIMEOUT" "$gw" 2>&1) || rc=$?
        if [ "$rc" -eq 0 ]; then
            echo "gateway-reachable: $gw replies to ICMP ($(echo "$out" | grep -E 'packets transmitted' | tr -d '\r'))"
            return 0
        fi
        case "$out" in
            *"Network is unreachable"*|*"Network unreachable"*|*"No route to host"*|\
            *"connect: Network is unreachable"*)
                echo "gateway-reachable: this host has no route to $gw — the packet never left (our NIC or our routing table, not the router)" >&2
                return 3 ;;
            *"Operation not permitted"*|*"socket: Permission denied"*|*"Lacking privilege"*)
                echo "gateway-reachable: not permitted to open an ICMP socket as $(id -un); set GATEWAY_PORT, or allow ping" >&2
                return 3 ;;
        esac
        # Silent to ICMP. Fall through: with a port we can ask a second way.
    fi

    if [ -z "$GATEWAY_PORT" ]; then
        echo "gateway-reachable: $gw did not answer ${GATEWAY_COUNT} echo requests in ${GATEWAY_TIMEOUT}s" >&2
        echo "gateway-reachable: if this gateway does not answer ICMP at all, set GATEWAY_PORT — see the header" >&2
        return 1    # down: we asked, and nothing came back
    fi

    local trc=0
    _gw_tcp "$gw" "$GATEWAY_PORT" || trc=$?
    case "$trc" in
        0) echo "gateway-reachable: $gw is silent to ICMP but accepts TCP/$GATEWAY_PORT — it is alive and routing to us"
           return 0 ;;
        1) echo "gateway-reachable: $gw is silent to ICMP and RESET TCP/$GATEWAY_PORT — a reset is an answer, so it is alive"
           return 0 ;;
        3) echo "gateway-reachable: no route from this host to $gw — the packet never left" >&2
           return 3 ;;
    esac
    echo "gateway-reachable: $gw answered neither ICMP nor TCP/$GATEWAY_PORT" >&2
    return 1        # down: two ways of asking, no answer to either
}

surfactor_check check_gateway_reachable
