#!/usr/bin/env bash
# dhcp-lease.sh — "would a machine plugged in right now get an address?"
#
# Not "is the DHCP service running" and not "is 67/udp open" — you cannot port
# check UDP, and a dhcpd whose lease file is full, whose pool is exhausted or
# whose failover peer has taken the scope answers nothing while looking
# perfectly healthy in `systemctl status`. This reporter has a real DHCP
# conversation with a real server and reads the reply.
#
#   Demo-seed node: "DHCP lease issued" (Staff sign-in, Staff Wi-Fi)
#   Schedule:       every 5 min         expect_every: 900
#
# ── Two ways to ask, and which one you want ─────────────────────────────────
#
#   DHCPINFORM  (default, `dhcping -i`) — "I already have this address; tell me
#               the options for it." The server answers DHCPACK. It costs
#               nothing: no lease is taken, no pool is consumed, and it is safe
#               to run every five minutes for ever. It proves the server is
#               listening, answering, and authoritative for this subnet. It
#               does NOT prove there is a free address in the pool.
#
#   DHCPDISCOVER (DHCP_MODE=discover) — the real thing: broadcast a discover
#               with a made-up MAC and see whether an OFFER comes back. This is
#               the only check that proves the pool is not exhausted, and it is
#               the one that costs something — every run reserves an offer, and
#               on a small pool with a long lease time a five-minute schedule
#               will eat it. Run it hourly at most, from one host only, and
#               read the note on DHCP_MAC below.
#
# ── What it can conclude ────────────────────────────────────────────────────
#
#   up        a server answered: DHCPACK to our INFORM, or an OFFER to our
#             DISCOVER. Something is serving this subnet.
#   down      no answer. Nothing on this broadcast domain is doing DHCP, or the
#             relay is not relaying, or the scope is not authoritative here.
#             This is a check that ran: the packet went out and nothing came
#             back, which is precisely what a new machine would experience.
#   unknown   no dhcping(1)/nmap(1) to ask with, no timeout(1), no permission
#             to build a raw packet, or we could not read this host's own
#             address and MAC (DHCPINFORM needs both).
#
# ── What it CANNOT conclude ─────────────────────────────────────────────────
#
# **Which server answered.** DHCP is a broadcast protocol and the winner is
# whoever is quickest. A rogue server on the segment answers this check exactly
# as the real one does, and the lamp goes green. If a rogue is the failure you
# are watching for, compare the answering server's identity, which this check
# does not do.
#
# **That the address is usable.** An OFFER is not a lease, and a lease is not a
# working network — the offered address may collide, the gateway option may be
# wrong, and DNS options may point at a dead resolver. Those are the stops
# either side of this one.
#
# **Anything about a different VLAN.** DHCP is answered per broadcast domain, so
# this node means "DHCP works on the segment the probe is on" and nothing more.
# One probe per VLAN you care about, one node each. A single green lamp for a
# 40-VLAN estate is the most confident wrong answer this directory can give.
#
# **Whether the pool has room** — unless you are in `discover` mode. See above;
# this is the whole difference between the two.
#
# On Windows, run this question on the SERVER instead: see
# ../powershell/Check-DhcpScope.ps1, which reads scope statistics and can turn
# a nearly-exhausted pool amber before it empties. It answers a different half
# of the same question — that one sees the pool and cannot see the wire, this
# one sees the wire and cannot see the pool.
#
# ── Environment ─────────────────────────────────────────────────────────────
#
#   DHCP_MODE      inform     `inform` or `discover` — see above
#   DHCP_SERVER    unset      server to unicast an INFORM to. Unset broadcasts,
#                             which is the more faithful test (it is what a
#                             client does) but does not name which server the
#                             node is about.
#   DHCP_IFACE     auto       interface to ask on; default is the one carrying
#                             this host's default route
#   DHCP_ADDR      auto       our own address, for INFORM; read from DHCP_IFACE
#   DHCP_MAC       auto       our own MAC for INFORM. In `discover` mode a
#                             RANDOM locally-administered MAC is generated per
#                             run instead, so a repeated run does not keep
#                             re-offering one address — set DHCP_MAC to pin it
#                             if your server logs would rather see one client.
#   DHCP_TIMEOUT   5          seconds to wait for an answer
#   DHCPING_BIN    dhcping    path
#   NMAP_BIN       nmap       path; used for `discover` when dhcping is absent
#
#   plus the reporter's own SURFACTOR_* variables — see ../CONTRACT.md.
#
# Install: `apt install dhcping` (or `nmap` for the discover path). Both need
# to build raw packets: run as root, or give the binary CAP_NET_RAW with
# `setcap cap_net_raw+ep /usr/bin/dhcping`. Without either, this reports
# `unknown` — which is correct, and is not a DHCP outage.
#
# crontab:
#   */5 * * * * . /etc/surfactor.env && DHCP_SERVER=10.0.0.53 \
#       /opt/surfactor/reporters/bash/dhcp-lease.sh || true

set -u
. "$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)/report.sh"

DHCP_MODE="${DHCP_MODE:-inform}"
DHCP_SERVER="${DHCP_SERVER:-}"
DHCP_IFACE="${DHCP_IFACE:-}"
DHCP_ADDR="${DHCP_ADDR:-}"
DHCP_MAC="${DHCP_MAC:-}"
DHCP_TIMEOUT="${DHCP_TIMEOUT:-5}"
DHCPING_BIN="${DHCPING_BIN:-dhcping}"
NMAP_BIN="${NMAP_BIN:-nmap}"

# _dhcp_iface — the interface carrying the default route, or the first one that
# is up and is not loopback.
_dhcp_iface() {
    local iface=""
    if command -v ip >/dev/null 2>&1; then
        iface=$(ip -4 route show default 2>/dev/null | awk '/default/ {print $5; exit}')
        [ -n "$iface" ] || iface=$(ip -4 -o addr show up scope global 2>/dev/null |
                                   awk '{print $2; exit}')
    fi
    printf '%s' "$iface"
}

# A locally-administered, unicast MAC that is not anyone's. The 0x02 bit says
# "administered locally", which is exactly what this is.
_dhcp_random_mac() {
    printf '02:%02x:%02x:%02x:%02x:%02x' \
        $((RANDOM % 256)) $((RANDOM % 256)) $((RANDOM % 256)) \
        $((RANDOM % 256)) $((RANDOM % 256))
}

# The check. Exit 0 up / 1 down / 2 degraded / 3 unknown — nothing else means
# anything, and anything else is treated as `unknown` by report.sh.
check_dhcp_lease() {
    if ! command -v timeout >/dev/null 2>&1; then
        echo "dhcp-lease: no timeout(1); refusing to hang" >&2
        return 3    # could not check: no way to bound the attempt
    fi

    local iface="$DHCP_IFACE"
    [ -n "$iface" ] || iface=$(_dhcp_iface)

    case "$DHCP_MODE" in
        inform)   dhcp_inform "$iface" ;;
        discover) dhcp_discover "$iface" ;;
        *) echo "dhcp-lease: DHCP_MODE must be 'inform' or 'discover', not '$DHCP_MODE'" >&2
           return 3 ;;   # could not check: we do not know what to send
    esac
}

# DHCPINFORM: cheap, repeatable, takes nothing out of the pool.
dhcp_inform() {
    local iface="$1"
    if ! command -v "$DHCPING_BIN" >/dev/null 2>&1; then
        echo "dhcp-lease: no dhcping (apt install dhcping); set DHCPING_BIN, or DHCP_MODE=discover for the nmap path" >&2
        return 3    # could not check: the probe itself is not installed
    fi

    local addr="$DHCP_ADDR" mac="$DHCP_MAC"
    if [ -z "$addr" ] && [ -n "$iface" ] && command -v ip >/dev/null 2>&1; then
        addr=$(ip -4 -o addr show dev "$iface" 2>/dev/null | awk '{print $4; exit}' | cut -d/ -f1)
    fi
    if [ -z "$mac" ] && [ -n "$iface" ]; then
        mac=$(cat "/sys/class/net/$iface/address" 2>/dev/null)
    fi
    if [ -z "$addr" ] || [ -z "$mac" ]; then
        # A DHCPINFORM says "this is who I am"; without our own address and MAC
        # there is no INFORM to send. That is our problem, not the server's.
        echo "dhcp-lease: could not read this host's address/MAC on '${iface:-?}' — set DHCP_ADDR and DHCP_MAC" >&2
        return 3
    fi

    local -a args=(-i -c "$addr" -h "$mac" -t "$DHCP_TIMEOUT")
    [ -n "$DHCP_SERVER" ] && args+=(-s "$DHCP_SERVER")
    [ -n "$iface" ] && args+=(-I "$iface")

    local out rc=0
    out=$(timeout $((DHCP_TIMEOUT + 3)) "$DHCPING_BIN" "${args[@]}" 2>&1) || rc=$?
    if [ "$rc" -eq 0 ]; then
        echo "dhcp-lease: DHCPACK from ${DHCP_SERVER:-the broadcast domain} for $addr"
        return 0
    fi
    case "$out" in
        *"Operation not permitted"*|*"Permission denied"*|*"must be root"*|*"raw socket"*)
            echo "dhcp-lease: not permitted to build a DHCP packet as $(id -un) — run as root or setcap cap_net_raw+ep $DHCPING_BIN" >&2
            return 3 ;;   # could not check: the probe was not allowed to ask
        *"No such device"*|*"Cannot assign"*|*"Cannot find"*)
            echo "dhcp-lease: cannot send on interface '${iface:-?}' ($(echo "$out" | tail -1))" >&2
            return 3 ;;   # could not check: no wire to ask on
    esac
    echo "dhcp-lease: no DHCP answer on ${iface:-the default interface} within ${DHCP_TIMEOUT}s" >&2
    return 1    # down: the packet went out and nothing came back
}

# DHCPDISCOVER: the real client conversation, and the only one that proves the
# pool has an address left in it.
dhcp_discover() {
    local iface="$1"
    local mac="${DHCP_MAC:-$(_dhcp_random_mac)}"

    if command -v "$DHCPING_BIN" >/dev/null 2>&1; then
        local -a args=(-t "$DHCP_TIMEOUT" -h "$mac")
        if [ -n "$DHCP_SERVER" ]; then
            args+=(-s "$DHCP_SERVER")
        else
            args+=(-s 255.255.255.255)
        fi
        [ -n "$iface" ] && args+=(-I "$iface")
        local out rc=0
        out=$(timeout $((DHCP_TIMEOUT + 3)) "$DHCPING_BIN" "${args[@]}" 2>&1) || rc=$?
        if [ "$rc" -eq 0 ]; then
            echo "dhcp-lease: an OFFER came back for $mac — the pool has room"
            return 0
        fi
        case "$out" in
            *"Operation not permitted"*|*"Permission denied"*|*"must be root"*|*"raw socket"*)
                echo "dhcp-lease: not permitted to broadcast a DISCOVER as $(id -un)" >&2
                return 3 ;;
        esac
        echo "dhcp-lease: no OFFER for $mac within ${DHCP_TIMEOUT}s" >&2
        return 1
    fi

    if ! command -v "$NMAP_BIN" >/dev/null 2>&1; then
        echo "dhcp-lease: neither dhcping nor nmap is installed — nothing to ask with" >&2
        return 3    # could not check: the probe itself is not installed
    fi

    # nmap's broadcast-dhcp-discover needs no target and no address of its own,
    # which makes it the one that works from a host with no lease at all.
    local out rc=0
    out=$(timeout $((DHCP_TIMEOUT + 10)) "$NMAP_BIN" --script broadcast-dhcp-discover \
              ${iface:+-e "$iface"} 2>&1) || rc=$?
    case "$out" in
        *"requires root"*|*"QUITTING"*|*"Operation not permitted"*)
            echo "dhcp-lease: nmap could not open a raw socket as $(id -un) — run as root" >&2
            return 3 ;;
    esac
    if [ "$rc" -ne 0 ]; then
        echo "dhcp-lease: nmap reached no verdict (exit $rc)" >&2
        return 3    # could not check: the tool did not finish
    fi
    case "$out" in
        *"DHCPOFFER"*|*"IP Offered"*)
            echo "dhcp-lease: an OFFER came back ($(echo "$out" | grep -i 'IP Offered' | tr -d '\r' | head -1))"
            return 0 ;;
    esac
    echo "dhcp-lease: nmap broadcast a DISCOVER and no server offered anything" >&2
    return 1    # down: the broadcast went out and nothing came back
}

surfactor_check check_dhcp_lease
