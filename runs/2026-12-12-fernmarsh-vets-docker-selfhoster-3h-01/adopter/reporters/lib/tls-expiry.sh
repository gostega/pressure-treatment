#!/usr/bin/env bash
# tls-expiry.sh — "how long until this certificate takes the service down?"
#
# The one check in this directory whose whole purpose is to go AMBER. Certificate
# expiry is the rare infrastructure failure you can see coming to the day, and a
# node that can only be green or red gives you the news on the morning it is
# already an outage. This one gives you a fortnight.
#
#   Demo-seed node: "TLS handshake completes" (pair it with a node of its own —
#                   see "Give it its own node" below)
#   Schedule:       every 15 min        expect_every: 2700
#
# ── What it can conclude ────────────────────────────────────────────────────
#
#   up        more than TLS_EXPIRY_WARN_DAYS (default 14) left.
#   degraded  inside the warning window. Nothing is broken yet and something
#             will be. This state is ASSERTED here, by this reporter, from a
#             threshold this reporter owns — surfactor holds no thresholds and
#             would never derive amber from anything (ADR 0009). Change the
#             number and you have changed what amber means, which is the right
#             place for that decision to live.
#   down      notAfter is in the past. Every client is being warned off right
#             now, and this has been avoidable for a fortnight.
#   down      notBefore is in the future — a certificate installed early, or a
#             clock that is wrong somewhere. Clients reject it either way.
#   unknown   we could not get a certificate to look at: the name will not
#             resolve, nothing is listening, the handshake failed, openssl is
#             missing. **No certificate in hand means no opinion about its
#             expiry.** The endpoint may well be down — that is the port check's
#             and tls-handshake.sh's job to say, not this one's, and saying it
#             here would put the same outage on two lamps with one of them
#             lying about why.
#
# ── Why the timing is not obvious ───────────────────────────────────────────
#
# Fourteen days is a default, not a recommendation. Set it from **how long a
# renewal actually takes you**, worst case, including the change window:
#
#   * ACME with automatic renewal: 7 days is plenty — if it has not renewed in
#     the first two thirds of its life, something is wrong and you want to know.
#   * a public CA with a purchase order in the way: 30, or you will find out
#     that procurement is closed for the holidays.
#   * an internal CA a person signs by hand: however long that person's leave is.
#
# Being told 90 days out is not a warning, it is noise, and a node that is amber
# for three months is a node people stop looking at.
#
# ── What it CANNOT conclude ─────────────────────────────────────────────────
#
# **Anything about the certificate the NEXT client will see.** Behind a load
# balancer we get one member per run, and a pool where one member was missed on
# renewal day reports green from the others. That failure needs a check per
# member, or a node per member.
#
# **Anything about the intermediates.** An intermediate that expires before the
# leaf breaks the chain exactly as an expired leaf does, and this reads the leaf
# only. tls-handshake.sh, which verifies the whole chain, is the one that
# catches it — on the day, and not before. Run both.
#
# **Whether the certificate is the RIGHT one.** A perfectly fresh certificate
# for the wrong name is green here. That is tls-handshake.sh's `-verify_hostname`.
#
# **That renewal has happened**, only that expiry is not near. A service still
# serving the old certificate after a renewal looks identical to one nobody has
# renewed, until the day it does not.
#
# ── Give it its own node ────────────────────────────────────────────────────
#
# Do not point this at the node tls-handshake.sh reports to. Two reporters on one
# node fight, the last PATCH wins, and surfactor will mark it **contested**
# (../CONTRACT.md §One node, one reporter). They are also two different claims:
# "TLS works" and "TLS will still work in a fortnight". The second is the one
# that gets acted on with time to spare.
#
# ── Environment ─────────────────────────────────────────────────────────────
#
#   TLS_HOST              required   host to connect to
#   TLS_PORT              443
#   TLS_SERVERNAME        $TLS_HOST  SNI, if it differs from the connect host
#   TLS_EXPIRY_WARN_DAYS  14         at or under this many days left: degraded
#   TLS_STARTTLS          unset      openssl's -starttls protocol, for a
#                                    certificate that is not on a TLS-wrapped
#                                    port: smtp, imap, pop3, ldap, postgres
#   TLS_TIMEOUT           10         seconds for the whole exchange
#   OPENSSL_BIN           openssl    path, for a cron PATH that has none
#
#   plus the reporter's own SURFACTOR_* variables — see ../CONTRACT.md.
#
# Note there is no TLS_CA here and that is deliberate: reading notAfter needs no
# trust decision, so this reporter deliberately does NOT verify. It will read the
# expiry of a self-signed certificate quite happily and tell you the truth about
# it. Whether the chain is trusted is tls-handshake.sh's question.
#
# crontab:
#   */15 * * * * . /etc/surfactor.env && TLS_HOST=portal.corp.example \
#       /opt/surfactor/reporters/bash/tls-expiry.sh || true

set -u
. "$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)/report.sh"

TLS_HOST="${TLS_HOST:-}"
TLS_PORT="${TLS_PORT:-443}"
TLS_SERVERNAME="${TLS_SERVERNAME:-}"
TLS_EXPIRY_WARN_DAYS="${TLS_EXPIRY_WARN_DAYS:-14}"
TLS_STARTTLS="${TLS_STARTTLS:-}"
TLS_TIMEOUT="${TLS_TIMEOUT:-10}"
OPENSSL_BIN="${OPENSSL_BIN:-openssl}"

_tlse_is_address() {
    case "$1" in
        *:*)                         return 0 ;;
        *[!0-9.]*)                   return 1 ;;
        [0-9]*.[0-9]*.[0-9]*.[0-9]*) return 0 ;;
        *)                           return 1 ;;
    esac
}

# The check. Exit 0 up / 1 down / 2 degraded / 3 unknown — nothing else means
# anything, and anything else is treated as `unknown` by report.sh.
check_tls_expiry() {
    if [ -z "$TLS_HOST" ]; then
        echo "tls-expiry: TLS_HOST must be set" >&2
        return 3    # could not check: we were not told what to look at
    fi
    if ! command -v "$OPENSSL_BIN" >/dev/null 2>&1; then
        echo "tls-expiry: no openssl; set OPENSSL_BIN if it is off PATH" >&2
        return 3    # could not check: the probe itself is not installed
    fi
    if ! command -v timeout >/dev/null 2>&1; then
        echo "tls-expiry: no timeout(1); refusing to hang" >&2
        return 3    # could not check: no way to bound the attempt
    fi
    if ! _tlse_is_address "$TLS_HOST" && command -v getent >/dev/null 2>&1; then
        if ! timeout "$TLS_TIMEOUT" getent hosts "$TLS_HOST" >/dev/null 2>&1; then
            echo "tls-expiry: cannot resolve $TLS_HOST — no certificate to read" >&2
            return 3
        fi
    fi

    local sni="${TLS_SERVERNAME:-$TLS_HOST}"
    local -a args=(s_client -connect "$TLS_HOST:$TLS_PORT" -servername "$sni")
    [ -n "$TLS_STARTTLS" ] && args+=(-starttls "$TLS_STARTTLS")

    # No -verify_return_error: an untrusted or expired chain still HAS a
    # notAfter, and reading it is the whole job. Trust is the other reporter's
    # question.
    local pem
    pem=$(timeout "$TLS_TIMEOUT" "$OPENSSL_BIN" "${args[@]}" </dev/null 2>/dev/null |
          "$OPENSSL_BIN" x509 2>/dev/null)
    if [ -z "$pem" ]; then
        # The endpoint may be down, the port may be filtered, the handshake may
        # have failed. All of those are somebody else's node. Ours says nothing.
        echo "tls-expiry: no certificate obtained from $TLS_HOST:$TLS_PORT — no opinion about its expiry" >&2
        return 3
    fi

    local subject enddate startdate end start now days
    subject=$(printf '%s\n' "$pem" | "$OPENSSL_BIN" x509 -noout -subject 2>/dev/null |
              sed 's/^subject= *//')
    enddate=$(printf '%s\n' "$pem" | "$OPENSSL_BIN" x509 -noout -enddate 2>/dev/null | cut -d= -f2-)
    startdate=$(printf '%s\n' "$pem" | "$OPENSSL_BIN" x509 -noout -startdate 2>/dev/null | cut -d= -f2-)
    if [ -z "$enddate" ]; then
        echo "tls-expiry: could not read notAfter from the certificate $TLS_HOST:$TLS_PORT served" >&2
        return 3    # could not check: we have bytes but not a date
    fi

    end=$(date -u -d "$enddate" +%s 2>/dev/null) ||
        end=$(date -u -j -f '%b %d %T %Y %Z' "$enddate" +%s 2>/dev/null) || {
            # BSD/macOS date takes a different dialect; if neither parsed it we
            # would be guessing, and a guess about a date is a guess about a
            # lamp colour.
            echo "tls-expiry: cannot parse notAfter '$enddate' with this date(1)" >&2
            return 3
        }
    now=$(date -u +%s)

    if [ -n "$startdate" ]; then
        start=$(date -u -d "$startdate" +%s 2>/dev/null) || start=""
        if [ -n "$start" ] && [ "$start" -gt "$now" ]; then
            echo "tls-expiry: NOT YET VALID — notBefore is $startdate. Clients reject it now." >&2
            return 1
        fi
    fi

    if [ "$end" -le "$now" ]; then
        echo "tls-expiry: EXPIRED on $enddate — $subject" >&2
        return 1    # down: every client is being warned off, right now
    fi

    days=$(( (end - now) / 86400 ))
    if [ "$days" -le "$TLS_EXPIRY_WARN_DAYS" ]; then
        echo "tls-expiry: ${days}d left (notAfter $enddate), threshold ${TLS_EXPIRY_WARN_DAYS}d — $subject" >&2
        return 2    # degraded: asserted here, from a threshold this file owns
    fi
    echo "tls-expiry: ${days}d left (notAfter $enddate) — $subject"
    return 0
}

surfactor_check check_tls_expiry
