#!/usr/bin/env bash
# LOCAL COPY of surfactor v0.10.0 bash/smtp-auth.sh with ONE change: the transcript filter also keeps swaks "<**" lines
# (error replies such as "<** 535 5.7.8 ..."), without which a refused login read as `unknown`, never `down`. See issues/01.
# smtp-auth.sh — "will the submission service accept a real login?"
#
# Not "is TCP 587 open", and not "does it print a banner". A mail server whose
# SASL back end has lost its password database listens perfectly, greets
# perfectly, advertises AUTH perfectly, and rejects every user — and nobody can
# send mail. This reporter does a genuine AUTH LOGIN (or PLAIN) exchange over
# STARTTLS with a real account and reads the server's reply code.
#
#   Demo-seed node: "SMTP AUTH accepted" (Email Flow, stop 6)
#   Schedule:       every 5 min          expect_every: 900
#
# ── What it can conclude ────────────────────────────────────────────────────
#
#   up        235. The server ran the authentication, reached its password
#             store and said yes. Everything behind SASL is working.
#   degraded  it greeted us, and then something was missing rather than wrong:
#             EHLO advertised no AUTH at all, or STARTTLS was required by our
#             configuration and not offered. The service is answering and is in
#             no state to accept a submission — the early sign of a failure
#             that takes the path down, which is exactly what amber is for.
#   down      535 (or 534/538). The server ran the authentication and refused
#             it. See the account note below: this is the one outcome that
#             depends on the probe's own account staying sound.
#   unknown   no banner, no connection, a name that will not resolve, a 4xx
#             temporary failure, swaks not installed, or a transcript we
#             cannot read as a verdict.
#
# ── Why a refused CONNECTION is `unknown` here and `down` next door ─────────
#
# check-tcp-port.sh calls a refused connection `down`, and this file calls it
# `unknown`. That is not an inconsistency, it is the two nodes asking two
# questions. "TCP 587 accepting" is *about* the port, so a refusal is that
# node's answer and it goes red. "SMTP AUTH accepted" is about the
# authentication stack, and a connection that never produced a banner exercised
# none of it — we have no opinion on whether SASL would have said yes. Give
# both nodes to the same server and a dead mail host reads: TCP 587 red, SMTP
# AUTH grey. One outage, two honest and different answers, and the red one
# names the stop that actually failed.
#
# Run them as separate nodes for this reason. One node fed by both would flap.
#
# ── What it CANNOT conclude ─────────────────────────────────────────────────
#
#   * That mail is DELIVERED. AUTH accepted means the front door opened; a
#     queue that never drains, a relay that rejects the recipient and a
#     mailbox nobody can read all still say 235 here. That is what the
#     end-to-end canary (python/mail_canary.py) is for, on its own node.
#   * Anything about port 25 inbound, about your SPF/DKIM, or about the other
#     member of an MX pair. Point SMTP_HOST at one host and you are checking
#     that host; point it at a load-balanced name and you are checking
#     whichever one you got today.
#   * Whether TLS is any *good*. `SMTP_STARTTLS=require` proves STARTTLS was
#     offered and the handshake completed. Certificate verification is off by
#     default because submission endpoints on internal names very often have a
#     private CA; set SMTP_TLS_VERIFY=1 (and SMTP_CA if you need to name the
#     bundle) where the certificate is part of the claim.
#
# ── The test account is part of the check ───────────────────────────────────
#
# `down` here means "the server refused THIS account". That is a true statement
# about the service only while the account itself is sound, so:
#
#   * create a dedicated mailbox (surfactor-smtp-probe) used by nothing else
#   * exempt it from password expiry and, if you can, from lockout — a lockout
#     from somewhere unrelated would put a red lamp on your board
#   * do not let it send anywhere: `--quit-after AUTH` means this reporter never
#     submits a message, so the account needs no send rights at all
#   * rotate the password on a calendar, not during an outage
#
# ── Environment ─────────────────────────────────────────────────────────────
#
#   SMTP_HOST        required   submission host (mail01.corp.example)
#   SMTP_PORT        587        submission; 465 wants SMTP_STARTTLS=implicit
#   SMTP_USER        required   the probe account's user name
#   SMTP_PASSWORD    required   its password — environment only, never argv
#   SMTP_AUTH        LOGIN      LOGIN | PLAIN | CRAM-MD5 — whatever your server
#                               advertises; the reply code is read either way
#   SMTP_STARTTLS    require    require | implicit | off
#                               `require` fails the connection if STARTTLS is
#                               not offered (and that is reported `degraded`);
#                               `implicit` is TLS from the first byte, for 465;
#                               `off` puts the password on the wire in the
#                               clear and is for a lab and nothing else
#   SMTP_TLS_VERIFY  unset      1 to verify the server certificate
#   SMTP_CA          unset      CA bundle to verify against
#   SMTP_HELO        hostname   the EHLO name to send
#   SMTP_FROM        $SMTP_USER the MAIL FROM used to open the transaction
#   SMTP_TIMEOUT     15         seconds for the whole exchange
#   SWAKS_BIN        swaks      path to swaks, for a cron PATH that has none
#
#   plus the reporter's own SURFACTOR_* variables — see ../CONTRACT.md.
#
# **The password never appears in argv.** swaks reads it from
# `SWAKS_OPT_auth_password`, which this script sets from SMTP_PASSWORD for the
# lifetime of the call. `--auth-password` on the command line would put it in
# `ps`, in the shell history and in the crontab, which CONTRACT.md §Secrets
# forbids.
#
# **And it never appears in the output.** swaks' transcript prints the client
# side of the exchange, so `-> TGFiUGFzc3cwcmQh` is your password in base64,
# one `base64 -d` from plaintext, in whatever captured the reporter's stdout.
# Only server lines (`<-`) are kept below, and that filter is the reason this
# script parses a transcript instead of printing one.
#
# Install: `apt install swaks` / `dnf install swaks`. It is a single Perl
# script with no modules to install for plain AUTH, so it copies onto a locked
# down box next to this file if the package is not available.
#
# crontab (the credentials come from a root-owned env file, never from here):
#   */5 * * * * . /etc/surfactor.env && /opt/surfactor/reporters/bash/smtp-auth.sh || true

set -u
. "${SURFACTOR_REPORT_LIB:-$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)/report.sh}"

SMTP_HOST="${SMTP_HOST:-}"
SMTP_PORT="${SMTP_PORT:-587}"
SMTP_USER="${SMTP_USER:-}"
SMTP_PASSWORD="${SMTP_PASSWORD:-}"
SMTP_AUTH="${SMTP_AUTH:-LOGIN}"
SMTP_STARTTLS="${SMTP_STARTTLS:-require}"
SMTP_TLS_VERIFY="${SMTP_TLS_VERIFY:-}"
SMTP_CA="${SMTP_CA:-}"
SMTP_HELO="${SMTP_HELO:-$(hostname -f 2>/dev/null || hostname)}"
SMTP_FROM="${SMTP_FROM:-$SMTP_USER}"
SMTP_TIMEOUT="${SMTP_TIMEOUT:-15}"
SWAKS_BIN="${SWAKS_BIN:-swaks}"

# The check. Exit 0 up / 1 down / 2 degraded / 3 unknown — nothing else means
# anything, and anything else is treated as `unknown` by report.sh.
check_smtp_auth() {
    if [ -z "$SMTP_HOST" ] || [ -z "$SMTP_USER" ] || [ -z "$SMTP_PASSWORD" ]; then
        echo "smtp-auth: SMTP_HOST, SMTP_USER and SMTP_PASSWORD must be set" >&2
        return 3    # could not check: we were not told what to authenticate as
    fi
    if ! command -v "$SWAKS_BIN" >/dev/null 2>&1; then
        echo "smtp-auth: no swaks (apt install swaks); set SWAKS_BIN if it is off PATH" >&2
        return 3    # could not check: the probe itself is not installed
    fi
    if ! command -v timeout >/dev/null 2>&1; then
        echo "smtp-auth: no timeout(1); refusing to hang" >&2
        return 3    # could not check: no way to bound the attempt
    fi

    # Resolve as its own step, for the reason check-tcp-port.sh spells out at
    # length: with the resolver gone, getaddrinfo does not fail, it hangs, and
    # the probe is killed having printed nothing we could classify.
    case "$SMTP_HOST" in
        *[!0-9.]*)
            if command -v getent >/dev/null 2>&1; then
                if ! timeout 5 getent hosts "$SMTP_HOST" >/dev/null 2>&1; then
                    echo "smtp-auth: cannot resolve $SMTP_HOST" >&2
                    return 3    # could not check: we never found the server
                fi
            fi ;;
    esac

    local -a args=(--server "$SMTP_HOST" --port "$SMTP_PORT"
                   --helo "$SMTP_HELO"
                   --from "$SMTP_FROM" --to "$SMTP_FROM"
                   --auth "$SMTP_AUTH" --auth-user "$SMTP_USER"
                   --quit-after AUTH --timeout "$SMTP_TIMEOUT")

    case "$SMTP_STARTTLS" in
        require)  args+=(--tls) ;;                 # STARTTLS, and fail without it
        implicit) args+=(--tls-on-connect) ;;      # 465
        off)      ;;                               # lab only; see the header
        *)        echo "smtp-auth: SMTP_STARTTLS must be require|implicit|off, not '$SMTP_STARTTLS'" >&2
                  return 3 ;;                      # could not check: our own configuration
    esac
    if [ -n "$SMTP_TLS_VERIFY" ]; then
        args+=(--tls-verify)
        [ -n "$SMTP_CA" ] && args+=(--tls-ca-path "$SMTP_CA")
    fi

    # --quit-after AUTH: this reporter authenticates and hangs up. It never
    # submits a message, so nothing is delivered anywhere and the probe account
    # needs no send rights. Delivery is the canary's question, on its own node.
    local out code=0
    out=$(SWAKS_OPT_auth_password="$SMTP_PASSWORD" \
          timeout "$(( SMTP_TIMEOUT + 10 ))" "$SWAKS_BIN" "${args[@]}" 2>&1) || code=$?

    # REDACT FIRST, before anything is printed or matched. swaks echoes the
    # client side of the exchange, which includes the base64 of the password.
    # `<-` is the server talking; `***` and `===` are swaks' own status lines.
    # Nothing we send survives this filter.
    local server
    server=$(printf '%s\n' "$out" | grep -E '^(<-|<\*\*|\*\*\*|===)' || true)

    smtp_auth_verdict "$server" "$code"
}

# smtp_auth_verdict TRANSCRIPT CODE — read the server's half of the exchange.
#
# The reply code is the verdict and swaks' exit status is only used to notice
# that it never ran. That is the same shape as radius-auth.sh, and for the same
# reason: a tool's exit code compresses "refused" and "never answered" into one
# number, and those two are the whole distinction this reporter exists to make.
smtp_auth_verdict() {
    local t="$1" code="$2"

    case "$t" in
        *" 235 "*)
            echo "smtp-auth: AUTH $SMTP_AUTH accepted for $SMTP_USER by $SMTP_HOST:$SMTP_PORT"
            return 0 ;;    # up: it ran the authentication and said yes
        *" 535 "*|*" 534 "*|*" 538 "*)
            echo "smtp-auth: authentication REFUSED for $SMTP_USER by $SMTP_HOST:$SMTP_PORT —$(printf '%s' "$t" | grep -oE ' 53[458] .*' | tail -1)" >&2
            return 1 ;;    # down: it ran the authentication and said no
    esac

    # No banner means no conversation: we exercised none of the authentication
    # stack, so we have no opinion about it. The TCP node is the one that is
    # supposed to go red here.
    case "$t" in
        *" 220 "*) ;;
        *)
            if [ "$code" = "124" ]; then
                echo "smtp-auth: no banner from $SMTP_HOST:$SMTP_PORT within ${SMTP_TIMEOUT}s" >&2
            else
                echo "smtp-auth: no banner from $SMTP_HOST:$SMTP_PORT (swaks exit $code)" >&2
            fi
            return 3 ;;    # could not check: nothing to authenticate against
    esac

    # It greeted us. Everything from here is a statement about a service that
    # is answering, so the amber branch is available and honest.
    if ! printf '%s' "$t" | grep -qE '250[- ]AUTH'; then
        echo "smtp-auth: $SMTP_HOST:$SMTP_PORT greeted us and advertised no AUTH — nobody can submit" >&2
        return 2       # degraded: answering, and in no state to take a submission
    fi
    if [ "$SMTP_STARTTLS" = "require" ] && ! printf '%s' "$t" | grep -qE '250[- ]STARTTLS'; then
        echo "smtp-auth: STARTTLS required and not offered by $SMTP_HOST:$SMTP_PORT" >&2
        return 2       # degraded: answering, and refusing to protect the credential
    fi

    case "$t" in
        *" 45"[0-9]" "*|*" 42"[0-9]" "*|*" 43"[0-9]" "*)
            echo "smtp-auth: temporary failure — $(printf '%s' "$t" | grep -oE ' 4[0-9][0-9] .*' | tail -1)" >&2
            return 3 ;;    # could not check: it asked us to come back later
    esac

    echo "smtp-auth: no AUTH verdict in the reply (swaks exit $code): $(printf '%s' "$t" | tail -1)" >&2
    return 3               # could not check: a transcript we cannot read is not a verdict
}

surfactor_check check_smtp_auth
