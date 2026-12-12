#!/usr/bin/env bash
# dns-answer.sh — "does THIS resolver answer THIS question, correctly?"
#
# Not "is 53/udp open", and not "does the name resolve from here". A resolver
# that is listening, has lost its forwarders and answers SERVFAIL for everything
# passes a port check. A resolver that answers a stale record because its zone
# transfer stopped three weeks ago passes "does the name resolve". This reporter
# asks a NAMED resolver a NAMED question and compares the answer to what you
# said it should be.
#
#   Demo-seed node: "Internal DNS answers" (Email Flow stop 3, and most paths)
#                   "External DNS resolution" (Email Flow stop 9)
#   Schedule:       every 60 s          expect_every: 180
#
# ── What it can conclude ────────────────────────────────────────────────────
#
#   up        the resolver answered, and (where DNS_EXPECT is set) the answer
#             was the one you named.
#   down      the resolver answered and the answer was wrong or empty —
#             NXDOMAIN for a name that exists, SERVFAIL, or a record pointing
#             somewhere it should not. It is doing its job badly, which is a
#             check that ran.
#   down      (DNS_SUBJECT=resolver, the default) the resolver did not answer
#             at all. The node names the resolver, so its silence IS the
#             failure — we asked the thing the lamp is about.
#   unknown   (DNS_SUBJECT=record) the resolver did not answer at all. The node
#             names something the RECORD is about and this resolver is merely
#             the road to it, so we could not ask the question — see below.
#   unknown   no dig(1), no timeout(1), or no question to ask.
#
# ── The two subjects, and why one outage gives two honest answers ───────────
#
# The same dead resolver is a red lamp on one node and a grey one on the next,
# and both are right:
#
#   DNS_SUBJECT=resolver   "Internal DNS answers". The resolver is what the
#                          node claims about. Silence is a failed claim: down.
#   DNS_SUBJECT=record     "realm DNS: Kerberos SRV", "External DNS
#                          resolution" behind an internal forwarder. The node
#                          claims something about a ZONE, and this resolver is
#                          the road we take to reach it. A broken road tells us
#                          nothing about the destination: unknown.
#
# reporters/lab shows exactly this — one `break dns`, "Internal DNS answers"
# red and "realm DNS: Kerberos SRV" grey in the same second. Getting it the
# other way round would paint a healthy Active Directory zone red because a
# forwarder died, and the path would break at the wrong stop.
#
# ── What it CANNOT conclude ─────────────────────────────────────────────────
#
# Nothing about any resolver but the one in DNS_SERVER — this is a direct query
# to a named server and never a walk of /etc/resolv.conf, deliberately, so that
# the node means one machine. Nothing about recursion depth, DNSSEC validation,
# or whether clients are actually configured to use this resolver. And nothing
# about the record's correctness beyond the string you gave it: DNS_EXPECT is
# your assertion, and a record that legitimately changed will report `down`
# until you update the reporter. That is the check working; write the expected
# value in the node's description so whoever sees the lamp knows where to look.
#
# ── The trap this file exists to avoid ──────────────────────────────────────
#
# `dig +short` writes its failure to STDOUT, not stderr:
#
#     $ dig +short @192.0.2.1 A mail.corp.example
#     ;; communications error to 192.0.2.1#53: timed out
#     ;; no servers could be reached
#
# So the obvious check — capture the output, test it for emptiness — sees a
# NON-EMPTY string when the resolver is dead and reports `up` for a DNS server
# that is not running, with the error text printed beside the green row. The
# lab's placeholder did that on its first `break dns` run. The fix, below, is
# to strip the `;;` comment lines and trust dig's exit code for the difference
# between "answered, with nothing" and "did not answer".
#
# ── Environment ─────────────────────────────────────────────────────────────
#
#   DNS_SERVER     required   the resolver to ask, by address (a name here
#                             would need a resolver to find, which is the
#                             thing under test)
#   DNS_NAME       required   the question, e.g. mail.corp.example
#   DNS_TYPE       A          record type: A, AAAA, MX, SRV, TXT, PTR, …
#   DNS_EXPECT     unset      the answer you expect. Unset means "any answer
#                             will do", which is a much weaker claim — set it.
#                             Matched against the answer lines; a multi-line
#                             answer passes if ANY line matches exactly.
#   DNS_SUBJECT    resolver   `resolver` or `record` — see above. This is the
#                             one setting that changes what a red lamp means.
#   DNS_PORT       53
#   DNS_TIMEOUT    3          seconds per try
#   DNS_TRIES      2
#   DIG_BIN        dig        path, for a cron PATH that has none
#
#   plus the reporter's own SURFACTOR_* variables — see ../CONTRACT.md.
#
# Install: `apt install dnsutils` / `dnf install bind-utils`.
#
# crontab:
#   * * * * * . /etc/surfactor.env && DNS_SERVER=10.0.0.53 DNS_NAME=mail.corp.example \
#       DNS_EXPECT=10.0.4.25 /opt/surfactor/reporters/bash/dns-answer.sh || true

set -u
. "$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)/report.sh"

DNS_SERVER="${DNS_SERVER:-}"
DNS_NAME="${DNS_NAME:-}"
DNS_TYPE="${DNS_TYPE:-A}"
DNS_EXPECT="${DNS_EXPECT:-}"
DNS_SUBJECT="${DNS_SUBJECT:-resolver}"
DNS_PORT="${DNS_PORT:-53}"
DNS_TIMEOUT="${DNS_TIMEOUT:-3}"
DNS_TRIES="${DNS_TRIES:-2}"
DIG_BIN="${DIG_BIN:-dig}"

# The check. Exit 0 up / 1 down / 2 degraded / 3 unknown — nothing else means
# anything, and anything else is treated as `unknown` by report.sh.
check_dns_answer() {
    if [ -z "$DNS_SERVER" ] || [ -z "$DNS_NAME" ]; then
        echo "dns-answer: DNS_SERVER and DNS_NAME must be set" >&2
        return 3    # could not check: we were not told what to ask, or whom
    fi
    if ! command -v "$DIG_BIN" >/dev/null 2>&1; then
        echo "dns-answer: no dig (apt install dnsutils); set DIG_BIN if it is off PATH" >&2
        return 3    # could not check: the probe itself is not installed
    fi
    if ! command -v timeout >/dev/null 2>&1; then
        echo "dns-answer: no timeout(1); refusing to hang" >&2
        return 3    # could not check: no way to bound the attempt
    fi
    case "$DNS_SUBJECT" in
        resolver|record) : ;;
        *) echo "dns-answer: DNS_SUBJECT must be 'resolver' or 'record', not '$DNS_SUBJECT'" >&2
           return 3 ;;   # could not check: we do not know what the lamp means
    esac

    # The state a silent resolver earns. This is the whole DNS_SUBJECT setting.
    local silence=1
    [ "$DNS_SUBJECT" = "record" ] && silence=3

    # Budget every try, plus a second of slack and one for dig's own start-up.
    local budget=$(( (DNS_TIMEOUT + 1) * DNS_TRIES + 1 ))
    local raw rc=0
    raw=$(timeout "$budget" "$DIG_BIN" +short "+time=$DNS_TIMEOUT" "+tries=$DNS_TRIES" \
              -p "$DNS_PORT" "@$DNS_SERVER" "$DNS_TYPE" "$DNS_NAME" 2>/dev/null) || rc=$?

    if [ "$rc" -ne 0 ]; then
        # dig itself says it never got a reply. Exit 9 is "no reply from
        # server"; 124 is our own timeout(1) killing it. Neither is an answer.
        if [ "$DNS_SUBJECT" = "record" ]; then
            echo "dns-answer: $DNS_SERVER did not answer (dig exit $rc) — we could not ask about $DNS_NAME" >&2
        else
            echo "dns-answer: $DNS_SERVER did not answer at all (dig exit $rc)" >&2
        fi
        return "$silence"
    fi

    # ;; lines are dig's own diagnostics on stdout — the trap in the header.
    # They are never part of an answer, so they go before anything is judged.
    local answer
    answer=$(printf '%s\n' "$raw" | grep -v '^;;' | grep -v '^[[:space:]]*$')

    if [ -z "$answer" ]; then
        # The server answered, and its answer was "nothing" — NXDOMAIN, an
        # empty NOERROR, or SERVFAIL. It ran, so this is `down` whichever
        # subject the node has: for `record` the zone really is missing the
        # record, and for `resolver` it failed to resolve a name we said exists.
        echo "dns-answer: $DNS_SERVER returned no $DNS_TYPE answer for $DNS_NAME" >&2
        return 1
    fi

    if [ -n "$DNS_EXPECT" ]; then
        local line
        while IFS= read -r line; do
            # dig prints most record data with a trailing dot and MX/SRV with
            # their priority; compare the whole line and also its last field,
            # so DNS_EXPECT can be either 'mail.corp.example.' or the target
            # of an SRV without the operator counting fields.
            if [ "$line" = "$DNS_EXPECT" ] ||
               [ "${line%.}" = "${DNS_EXPECT%.}" ] ||
               [ "${line##* }" = "$DNS_EXPECT" ] ||
               [ "${line##* }" = "$DNS_EXPECT." ]; then
                echo "dns-answer: $DNS_SERVER answers $DNS_TYPE $DNS_NAME -> $line (as expected)"
                return 0
            fi
        done <<<"$answer"
        echo "dns-answer: $DNS_SERVER answers $DNS_TYPE $DNS_NAME -> $(echo "$answer" | tr '\n' ' ')" >&2
        echo "dns-answer: expected '$DNS_EXPECT' — answering wrongly is still a no" >&2
        return 1    # down: it ran, and it got the answer wrong
    fi

    echo "dns-answer: $DNS_SERVER answers $DNS_TYPE $DNS_NAME -> $(echo "$answer" | tr '\n' ' ')"
    return 0
}

surfactor_check check_dns_answer
