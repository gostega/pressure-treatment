#!/usr/bin/env bash
# radius-auth.sh — "does RADIUS actually accept an authentication?"
#
# Not "is UDP/1812 open". A RADIUS server that is listening, has lost its
# connection to Active Directory, and rejects every user answers a port check
# perfectly. This reporter sends a real Access-Request for a real test account with
# radclient (freeradius-utils) and reads the reply packet.
#
#   Demo-seed node: "RADIUS accepts auth" (VPN access stop 3, Staff Wi-Fi stop 3)
#   Schedule:       every 5 min          expect_every: 900
#
# ── What it can conclude ────────────────────────────────────────────────────
#
#   up        Access-Accept. The server ran the policy, reached its identity
#             store and said yes. This is the only outcome that proves the
#             whole authentication chain behind RADIUS is working.
#   down      Access-Reject. The server ran and refused an authentication that
#             is supposed to succeed. See the warning below — this is the one
#             state that depends on the test account staying valid.
#   unknown   No reply at all, or a reply we cannot read as a verdict.
#
# ── What it CANNOT conclude, and why silence is not `down` ──────────────────
#
# RADIUS is UDP and a server that dislikes your request does not say so. These
# three are indistinguishable from the client side, and all three are silence:
#
#   * the server is dead
#   * a firewall is dropping 1812/udp
#   * the shared secret is wrong, or this host is not a configured NAS client —
#     FreeRADIUS and NPS both DISCARD such packets rather than answering
#
# The third is a fault in the probe's own configuration, not in the service, so
# "no reply" cannot be turned into a red lamp without occasionally lying about a
# perfectly healthy RADIUS. It is `unknown` (reporters/CONTRACT.md, spec §0). Pair
# the node with `expect_every` so a probe that goes silent shows as stale, and
# if you genuinely want silence to be red, say so per node with the dead man's
# switch (`"on_timeout": "down"`) rather than by editing this rule.
#
# An Access-Challenge is also `unknown`: the server is alive and talking, but it
# wants an EAP conversation this PAP probe is not having. Use radius-8021x.sh —
# for an 802.1X estate that is the more faithful test anyway.
#
# ── The test account is part of the check ───────────────────────────────────
#
# `down` here means "the server refused this account". That is a true statement
# about the service only while the account itself is sound, so:
#
#   * create a dedicated account (surfactor-radius-probe) used by nothing else
#   * exempt it from password expiry, and from account lockout if you can — a
#     lockout from somewhere unrelated would put a red lamp on your board
#   * give it a policy that permits it and nothing else: no VPN route, no VLAN
#   * rotate the password on a calendar, not on an outage
#
# If your policy will not allow an account like that, run the check anyway and
# treat `down` as "authentication is refused for the probe", which is still the
# earliest warning you will get — but write that in the node's description so
# whoever sees the lamp knows what it means.
#
# ── Environment ─────────────────────────────────────────────────────────────
#
#   RADIUS_SERVER     required   RADIUS host or IP (e.g. nps01.corp.example)
#   RADIUS_PORT       1812       auth port
#   RADIUS_SECRET     required   shared secret for this NAS client
#   RADIUS_USER       required   the test account's user name
#   RADIUS_PASSWORD   required   its password
#   RADIUS_NAS_IP     unset      NAS-IP-Address to send; some policies key on it
#   RADIUS_EXTRA      unset      extra request attributes, comma-separated, e.g.
#                                'Called-Station-Id=00-11-22-33-44-55,NAS-Port-Type=Wireless-802.11'
#   RADIUS_TIMEOUT    5          seconds per attempt
#   RADIUS_RETRIES    2          attempts before we call it silence
#   RADCLIENT_BIN     radclient  path to radclient, for a cron PATH that has none
#
#   plus the reporter's own SURFACTOR_* variables — see ../CONTRACT.md.
#
# Nothing sensitive is passed on the command line: the shared secret goes to
# radclient through `-S <file>` (mode 600, in a private temp dir) and the
# password goes in on stdin. radclient's output is captured and never echoed,
# because `-x` prints the request it sent — User-Password included.
#
# Install: `apt install freeradius-utils` / `dnf install freeradius-utils`.
#
# crontab (the secrets come from a root-owned env file, never from this line):
#   */5 * * * * . /etc/surfactor.env && /opt/surfactor/reporters/bash/radius-auth.sh || true

set -u
. "$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)/report.sh"

RADIUS_SERVER="${RADIUS_SERVER:-}"
RADIUS_PORT="${RADIUS_PORT:-1812}"
RADIUS_SECRET="${RADIUS_SECRET:-}"
RADIUS_USER="${RADIUS_USER:-}"
RADIUS_PASSWORD="${RADIUS_PASSWORD:-}"
RADIUS_NAS_IP="${RADIUS_NAS_IP:-}"
RADIUS_EXTRA="${RADIUS_EXTRA:-}"
RADIUS_TIMEOUT="${RADIUS_TIMEOUT:-5}"
RADIUS_RETRIES="${RADIUS_RETRIES:-2}"
RADCLIENT_BIN="${RADCLIENT_BIN:-radclient}"

# The check. Exit 0 up / 1 down / 2 degraded / 3 unknown — nothing else means
# anything, and anything else is treated as `unknown` by report.sh.
check_radius_auth() {
    if [ -z "$RADIUS_SERVER" ] || [ -z "$RADIUS_SECRET" ] ||
       [ -z "$RADIUS_USER" ] || [ -z "$RADIUS_PASSWORD" ]; then
        echo "radius-auth: RADIUS_SERVER, RADIUS_SECRET, RADIUS_USER and RADIUS_PASSWORD must be set" >&2
        return 3    # could not check: we were not told what to authenticate as
    fi
    if ! command -v "$RADCLIENT_BIN" >/dev/null 2>&1; then
        echo "radius-auth: no radclient (apt install freeradius-utils); set RADCLIENT_BIN if it is off PATH" >&2
        return 3    # could not check: the probe itself is not installed
    fi
    if ! command -v timeout >/dev/null 2>&1; then
        echo "radius-auth: no timeout(1); refusing to hang" >&2
        return 3    # could not check: no way to bound the attempt
    fi

    local dir
    dir=$(umask 077 && mktemp -d) || {
        echo "radius-auth: cannot create a private temp dir for the shared secret" >&2
        return 3    # could not check: nowhere private to put the shared secret
    }
    printf '%s' "$RADIUS_SECRET" >"$dir/secret"

    local code=0
    radius_auth_attempt "$dir/secret" || code=$?
    rm -rf -- "$dir"
    return "$code"
}

# The attempt itself, split out only so the secret file is removed on every
# path out — a RETURN trap would do it in fewer lines and in more bash versions
# than this has to run on.
radius_auth_attempt() {
    local secret_file="$1"

    local request="User-Name=\"$RADIUS_USER\",User-Password=\"$RADIUS_PASSWORD\""
    [ -n "$RADIUS_NAS_IP" ] && request="$request,NAS-IP-Address=$RADIUS_NAS_IP"
    [ -n "$RADIUS_EXTRA" ] && request="$request,$RADIUS_EXTRA"

    # Total budget: every attempt, plus a second of slack, plus one for start-up.
    local budget=$(( (RADIUS_TIMEOUT + 1) * (RADIUS_RETRIES + 1) + 1 ))

    local out code=0
    out=$(printf '%s\n' "$request" |
          timeout "$budget" "$RADCLIENT_BIN" -x -S "$secret_file" \
              -t "$RADIUS_TIMEOUT" -r "$RADIUS_RETRIES" \
              "$RADIUS_SERVER:$RADIUS_PORT" auth 2>&1) || code=$?

    # radclient's exit code cannot tell a reject from a timeout (both are 1 in
    # some builds), so the reply packet is the verdict and the code is only used
    # to notice that radclient never ran at all.
    case "$out" in
        *"Received Access-Accept"*)
            echo "radius-auth: Access-Accept for $RADIUS_USER from $RADIUS_SERVER"
            return 0 ;;    # up: it ran the policy and said yes
        *"Received Access-Reject"*)
            echo "radius-auth: Access-Reject for $RADIUS_USER from $RADIUS_SERVER" >&2
            return 1 ;;    # down: it ran the policy and refused
        *"Received Access-Challenge"*)
            echo "radius-auth: Access-Challenge — the policy wants EAP; use radius-8021x.sh" >&2
            return 3 ;;    # could not check: alive, but not answering this question
    esac

    if [ "$code" = "124" ]; then
        echo "radius-auth: no reply within ${budget}s (dead server, dropped packets or a secret this NAS is not configured with)" >&2
    else
        echo "radius-auth: radclient reached no verdict (exit $code); no Access-* reply seen" >&2
    fi
    return 3            # could not check: silence is not an answer
}

surfactor_check check_radius_auth
