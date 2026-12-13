#!/usr/bin/env bash
# tls-handshake.sh — "does TLS actually complete, and does the chain verify?"
#
# Not "is 443 accepting". reporters/lab has the row that proves the difference:
# `break cert` leaves "TCP 443 accepting" green and turns this one red, from the
# same second on the same socket. The port is fine. It is the certificate that
# expired, and every browser on the estate is showing an interstitial.
#
#   Demo-seed node: "TLS handshake completes" (Webmail UI stop 6)
#   Schedule:       every 60 s          expect_every: 180
#
# ── What it can conclude ────────────────────────────────────────────────────
#
#   up        a full handshake completed AND the chain verified against the CA
#             store, with the name matching. A client would have connected
#             without a warning.
#   down      the handshake failed, or it completed and verification failed —
#             expired, self-signed, an unknown issuer, a name mismatch, an
#             incomplete chain missing an intermediate, a protocol version or
#             cipher we and the server cannot agree on. Every one of those is
#             the service refusing to be used, which is a check that ran.
#   down      nothing is listening on the port: refused, reset, or silent. We
#             asked and the answer was no.
#   unknown   the name will not resolve; this host has no route out; openssl is
#             missing; the CA file we were told to verify against is not there.
#
# ── What it CANNOT conclude ─────────────────────────────────────────────────
#
# **Anything about a certificate that is merely getting old.** Expiry is a
# separate node with a separate reporter — tls-expiry.sh — because expiry is the
# one TLS fault you can see coming, and a node that can only be green or red
# cannot warn you. Run both against the same endpoint: this one is the outage,
# that one is the fortnight of notice.
#
# **That the SERVICE behind the TLS works.** A perfect handshake in front of a
# 502 is green here and useless to a user. That is a content check (TASK-97),
# and it wants its own stop.
#
# **Which certificate a load balancer will show the next client.** We see one
# member of the pool per run. Two nodes, or a check per member, if that matters.
#
# **Anything about client certificates or mutual TLS**, which this does not
# present, and about SNI beyond the one name given.
#
# ── Verifying against your own CA ───────────────────────────────────────────
#
# An internal PKI is the normal case, and `TLS_CA` points at its root. Leaving
# TLS_CA unset verifies against the system store, which is right for a public
# endpoint and WRONG for an internal one — with no CA in the store the check
# reports `down` for a certificate that every domain-joined machine trusts. If
# you find yourself wanting to skip verification, do not: the whole value of
# this node over the port check is that it verifies.
#
# ── Environment ─────────────────────────────────────────────────────────────
#
#   TLS_HOST       required   host to connect to
#   TLS_PORT       443
#   TLS_SERVERNAME $TLS_HOST  SNI to send, if it differs from the connect host
#                             (a load balancer's member address, say)
#   TLS_CA         unset      CA bundle to verify against; unset = system store
#   TLS_TIMEOUT    10         seconds for the whole handshake
#   OPENSSL_BIN    openssl    path, for a cron PATH that has none
#
#   plus the reporter's own SURFACTOR_* variables — see ../CONTRACT.md.
#
# crontab:
#   * * * * * . /etc/surfactor.env && TLS_HOST=portal.corp.example \
#       TLS_CA=/etc/ssl/corp-root.pem \
#       /opt/surfactor/reporters/bash/tls-handshake.sh || true

set -u
. "$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)/report.sh"

TLS_HOST="${TLS_HOST:-}"
TLS_PORT="${TLS_PORT:-443}"
TLS_SERVERNAME="${TLS_SERVERNAME:-}"
TLS_CA="${TLS_CA:-}"
TLS_TIMEOUT="${TLS_TIMEOUT:-10}"
OPENSSL_BIN="${OPENSSL_BIN:-openssl}"

# _tls_is_address HOST — true for a literal IPv4 or IPv6 address, which needs no
# resolver and must not be failed for the lack of one.
_tls_is_address() {
    case "$1" in
        *:*)                         return 0 ;;
        *[!0-9.]*)                   return 1 ;;
        [0-9]*.[0-9]*.[0-9]*.[0-9]*) return 0 ;;
        *)                           return 1 ;;
    esac
}

# _tls_resolvable HOST — 0 if it resolves, non-zero if it does not.
#
# Resolved as its own explicit step, for the reason check-tcp-port.sh documents
# at length: with a resolver gone, getaddrinfo does not fail, it HANGS, so the
# tool is killed by timeout(1) having printed nothing to classify. A name we
# never resolved tells us nothing about the service and must not be `down`.
_tls_resolvable() {
    _tls_is_address "$1" && return 0
    command -v getent >/dev/null 2>&1 || return 0   # nothing to check with; carry on
    timeout "$TLS_TIMEOUT" getent hosts "$1" >/dev/null 2>&1
}

# The check. Exit 0 up / 1 down / 2 degraded / 3 unknown — nothing else means
# anything, and anything else is treated as `unknown` by report.sh.
check_tls_handshake() {
    if [ -z "$TLS_HOST" ]; then
        echo "tls-handshake: TLS_HOST must be set" >&2
        return 3    # could not check: we were not told what to connect to
    fi
    if ! command -v "$OPENSSL_BIN" >/dev/null 2>&1; then
        echo "tls-handshake: no openssl; set OPENSSL_BIN if it is off PATH" >&2
        return 3    # could not check: the probe itself is not installed
    fi
    if ! command -v timeout >/dev/null 2>&1; then
        echo "tls-handshake: no timeout(1); refusing to hang" >&2
        return 3    # could not check: no way to bound the attempt
    fi
    if [ -n "$TLS_CA" ] && [ ! -r "$TLS_CA" ]; then
        # We were told to verify against a CA we cannot read. Verifying against
        # the system store instead would silently answer a different question,
        # and failing would blame the server for our missing file.
        echo "tls-handshake: TLS_CA '$TLS_CA' is missing or unreadable — refusing to verify against something else" >&2
        return 3
    fi
    if ! _tls_resolvable "$TLS_HOST"; then
        echo "tls-handshake: cannot resolve $TLS_HOST — we never reached the service" >&2
        return 3    # could not check: no address to connect to
    fi

    local sni="${TLS_SERVERNAME:-$TLS_HOST}"
    local -a args=(s_client -connect "$TLS_HOST:$TLS_PORT" -servername "$sni"
                   -verify_return_error -verify_hostname "$sni" -brief)
    if [ -n "$TLS_CA" ]; then
        args+=(-CAfile "$TLS_CA")
    fi

    local out rc=0
    # </dev/null so s_client shuts the connection rather than waiting for input.
    out=$(timeout "$TLS_TIMEOUT" "$OPENSSL_BIN" "${args[@]}" </dev/null 2>&1) || rc=$?

    if [ "$rc" -eq 0 ]; then
        case "$out" in
            *"Verification: OK"*|*"Verification error: ok"*)
                echo "tls-handshake: verified handshake with $TLS_HOST:$TLS_PORT ($(echo "$out" | grep -i 'Protocol version' | tr -d '\r' | head -1))"
                return 0 ;;
        esac
        # openssl exited 0 without saying the chain verified. We cannot read
        # that as success, and it is not evidence of failure either.
        echo "tls-handshake: openssl exited 0 without a verification verdict: $(echo "$out" | tr '\n' ' ' | cut -c1-160)" >&2
        return 3
    fi

    # Sort the failures by who they are about. Our own inability to send is
    # `unknown`; everything the far end did, or failed to do, is `down`.
    case "$out" in
        *"Network is unreachable"*|*"No route to host"*|*"Name or service not known"*|\
        *"nodename nor servname"*|*"Temporary failure in name resolution"*)
            echo "tls-handshake: could not reach $TLS_HOST:$TLS_PORT from this host — the packet never left ($(echo "$out" | tail -1))" >&2
            return 3 ;;   # could not check: our own networking, not theirs
        *"unable to get local issuer certificate"*|*"self-signed certificate"*|\
        *"self signed certificate"*|*"unable to verify the first certificate"*)
            echo "tls-handshake: chain does not verify — issuer unknown to $( [ -n "$TLS_CA" ] && echo "$TLS_CA" || echo 'the system CA store') ($(echo "$out" | grep -i 'verify' | tail -1))" >&2
            return 1 ;;   # down: it presented a chain and the chain is not good
        *"certificate has expired"*|*"certificate is not yet valid"*)
            echo "tls-handshake: the certificate is outside its validity window — see tls-expiry.sh for the warning you should have had" >&2
            return 1 ;;
        *"Hostname mismatch"*|*"hostname mismatch"*|*"certificate subject name"*)
            echo "tls-handshake: the certificate is not valid for '$sni'" >&2
            return 1 ;;
        *"Connection refused"*|*"connect:errno"*|*"Connection reset"*)
            echo "tls-handshake: nothing accepted a connection on $TLS_HOST:$TLS_PORT" >&2
            return 1 ;;   # down: we asked, and the answer was no
        *"alert"*|*"wrong version number"*|*"no protocols available"*|\
        *"handshake failure"*|*"sslv3 alert"*|*"unsupported protocol"*)
            echo "tls-handshake: the handshake failed ($(echo "$out" | grep -iE 'alert|error' | tail -1))" >&2
            return 1 ;;   # down: it answered, and would not complete TLS
    esac

    if [ "$rc" -eq 124 ]; then
        # Silent. A filtered port and an overloaded server look identical from
        # here, and both are "we asked and nothing came back" — the same
        # verdict check-tcp-port.sh gives an unanswered connection.
        echo "tls-handshake: no answer from $TLS_HOST:$TLS_PORT within ${TLS_TIMEOUT}s" >&2
        return 1
    fi
    echo "tls-handshake: openssl reached no verdict (exit $rc): $(echo "$out" | tr '\n' ' ' | cut -c1-160)" >&2
    return 3    # could not check: an error we cannot attribute is not a verdict
}

surfactor_check check_tls_handshake
