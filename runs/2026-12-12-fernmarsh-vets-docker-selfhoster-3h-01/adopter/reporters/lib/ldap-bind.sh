#!/usr/bin/env bash
# ldap-bind.sh — "does the directory bind and answer a query?"
#
# Everything that is not Kerberos authenticates against Active Directory over
# LDAP: the RADIUS server looking a user up, the printer's address book, the HR
# app's login, the VPN's group check. A DC can be issuing Kerberos tickets
# perfectly while LDAP is refusing binds — different service, different port,
# and on a busy DC a different failure. This reporter binds and reads one object.
#
#   Demo-seed node: "Active Directory: LDAP bind" (Staff Wi-Fi stop 4)
#   Schedule:       every 5 min          expect_every: 900
#
# ── What it can conclude ────────────────────────────────────────────────────
#
#   up        the bind succeeded and the search returned at least one entry.
#             The directory is up, our identity is valid and it will answer
#             queries — which is exactly what every LDAP consumer needs.
#   degraded  the bind succeeded and the search returned NOTHING. The service
#             works; the object we expect is not there or is not visible to us.
#             That is a directory going wrong (a failed replica, an ACL change,
#             a deleted probe object) without being unusable, so: amber.
#   down      the server answered and REFUSED the bind — invalid credentials.
#             See the account note below; this is the one outcome that depends
#             on the probe's own account staying sound.
#   unknown   nothing answered, TLS would not negotiate, ldapsearch is not
#             installed, or the base DN we were given does not exist (our
#             configuration, not the service's health).
#
# ── What it CANNOT conclude ─────────────────────────────────────────────────
#
#   * Whether the OTHER domain controllers are healthy. Point LDAP_URI at one
#     DC and you are checking that DC; point it at the domain name and you are
#     checking whichever one DNS hands you, which is a different check on
#     different days. For per-DC lamps, one node and one LDAP_URI each.
#   * Whether replication is current — see powershell/Check-AdReplication.ps1.
#     A DC can bind and search happily while serving three-day-old data.
#   * Anything about Kerberos, unless LDAP_SASL=gssapi, in which case a
#     failure could be either. Run kerberos-kinit.sh on its own node so the
#     board can tell you which half broke.
#
# ── The bind identity ───────────────────────────────────────────────────────
#
# Two ways, and the SASL one is better where you can have it:
#
#   simple  LDAP_BIND_DN + LDAP_BIND_PASSWORD. The password goes to ldapsearch
#           through `-y <file>` (mode 600, private temp dir) and never through
#           argv, because argv is visible in `ps` to every user on the box.
#           Use LDAPS or StartTLS (LDAP_URI=ldaps://…, or LDAP_STARTTLS=1) —
#           a simple bind over plain 389 puts the password on the wire, and
#           most AD estates now refuse it outright with LDAP signing enforced.
#   gssapi  LDAP_SASL=gssapi. No password anywhere: it uses the Kerberos
#           credential cache, so run kerberos-kinit.sh first (or point
#           KRB5CCNAME at a cache a keytab refreshes). This is the bind a real
#           domain member does.
#
# Give the probe a dedicated account with no rights beyond reading the object it
# queries, exempt from password expiry, used by nothing else. `down` here means
# "the directory refused this account", which is only news about the directory
# while the account itself is sound.
#
# ── Environment ─────────────────────────────────────────────────────────────
#
#   LDAP_URI            required   ldap://dc01.corp.example
#                                  or ldaps://dc01.corp.example:636
#   LDAP_BASE_DN        required   DC=corp,DC=example
#   LDAP_FILTER         (objectClass=*)   what must come back
#   LDAP_SCOPE          base       base | one | sub — `base` reads exactly the
#                                  base DN and is the cheapest honest query
#   LDAP_SASL           unset      set to `gssapi` to bind with a Kerberos ticket
#   LDAP_BIND_DN        unset      simple-bind DN or UPN (probe@corp.example)
#   LDAP_BIND_PASSWORD  unset      its password; never put it on a command line
#   LDAP_STARTTLS       unset      1 to add -ZZ (StartTLS on 389)
#   LDAP_TIMEOUT        10         seconds for the whole query
#   LDAPSEARCH_BIN      ldapsearch path, for a cron PATH that has none
#   KRB5CCNAME          unset      standard krb5 variable, honoured as-is
#
#   plus the reporter's own SURFACTOR_* variables — see ../CONTRACT.md.
#
# Install: `apt install ldap-utils` / `dnf install openldap-clients`.
#
# crontab:
#   */5 * * * * . /etc/surfactor.env && /opt/surfactor/reporters/bash/ldap-bind.sh || true

set -u
. "$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)/report.sh"

LDAP_URI="${LDAP_URI:-}"
LDAP_BASE_DN="${LDAP_BASE_DN:-}"
LDAP_FILTER="${LDAP_FILTER:-(objectClass=*)}"
LDAP_SCOPE="${LDAP_SCOPE:-base}"
LDAP_SASL="${LDAP_SASL:-}"
LDAP_BIND_DN="${LDAP_BIND_DN:-}"
LDAP_BIND_PASSWORD="${LDAP_BIND_PASSWORD:-}"
LDAP_STARTTLS="${LDAP_STARTTLS:-}"
LDAP_TIMEOUT="${LDAP_TIMEOUT:-10}"
LDAPSEARCH_BIN="${LDAPSEARCH_BIN:-ldapsearch}"

# The check. Exit 0 up / 1 down / 2 degraded / 3 unknown — nothing else means
# anything, and anything else is treated as `unknown` by report.sh.
check_ldap_bind() {
    if [ -z "$LDAP_URI" ] || [ -z "$LDAP_BASE_DN" ]; then
        echo "ldap-bind: LDAP_URI and LDAP_BASE_DN must be set" >&2
        return 3    # could not check: we were not told what to query
    fi
    if [ -z "$LDAP_SASL" ] && [ -n "$LDAP_BIND_DN" ] && [ -z "$LDAP_BIND_PASSWORD" ]; then
        echo "ldap-bind: LDAP_BIND_DN is set but LDAP_BIND_PASSWORD is not" >&2
        return 3    # could not check: half a credential is no credential
    fi
    if ! command -v "$LDAPSEARCH_BIN" >/dev/null 2>&1; then
        echo "ldap-bind: no ldapsearch (apt install ldap-utils); set LDAPSEARCH_BIN if it is off PATH" >&2
        return 3    # could not check: the probe itself is not installed
    fi
    if ! command -v timeout >/dev/null 2>&1; then
        echo "ldap-bind: no timeout(1); refusing to hang" >&2
        return 3    # could not check: no way to bound the attempt
    fi

    local dir=""
    local -a auth=()
    if [ "$(printf '%s' "$LDAP_SASL" | tr '[:upper:]' '[:lower:]')" = "gssapi" ]; then
        auth=(-Y GSSAPI)
    elif [ -n "$LDAP_BIND_DN" ]; then
        dir=$(umask 077 && mktemp -d) || {
            echo "ldap-bind: cannot create a private temp dir for the bind password" >&2
            return 3    # could not check: nowhere private to put the password
        }
        printf '%s' "$LDAP_BIND_PASSWORD" >"$dir/pw"
        auth=(-x -D "$LDAP_BIND_DN" -y "$dir/pw")
    else
        # No identity given: an anonymous simple bind. Active Directory usually
        # refuses it, which is a legitimate `down`-shaped answer to a question
        # nobody meant to ask — so say so rather than letting it look like an
        # outage.
        echo "ldap-bind: no LDAP_BIND_DN and no LDAP_SASL — an anonymous bind is not a health check" >&2
        return 3    # could not check: we were not told who to be
    fi
    [ -n "$LDAP_STARTTLS" ] && auth+=(-ZZ)

    local code=0
    ldap_bind_attempt "${auth[@]}" || code=$?
    [ -n "$dir" ] && rm -rf -- "$dir"
    return "$code"
}

# Split out only so the password file is removed on every path out.
ldap_bind_attempt() {
    local out code=0
    out=$(timeout "$(( LDAP_TIMEOUT + 5 ))" "$LDAPSEARCH_BIN" -LLL -o "nettimeout=$LDAP_TIMEOUT" \
              -H "$LDAP_URI" -b "$LDAP_BASE_DN" -s "$LDAP_SCOPE" \
              "$@" "$LDAP_FILTER" dn 2>&1) || code=$?

    if [ "$code" = "0" ]; then
        # -LLL prints `dn: …` per entry and nothing else. Zero entries with a
        # success code is the directory saying "I looked, and there is nothing"
        # — which is not an outage and is not health either.
        if printf '%s' "$out" | grep -q '^dn:'; then
            echo "ldap-bind: bound to $LDAP_URI and read $LDAP_BASE_DN"
            return 0    # up
        fi
        echo "ldap-bind: bound to $LDAP_URI but $LDAP_FILTER matched nothing under $LDAP_BASE_DN" >&2
        return 2        # degraded: it answered, and the answer was empty
    fi

    # ldapsearch exits with the LDAP result code, so the number IS the verdict.
    case "$code" in
        49)
            echo "ldap-bind: invalid credentials — the directory refused the bind" >&2
            return 1 ;;    # down: it answered, and the answer was no
        32)
            echo "ldap-bind: no such object — LDAP_BASE_DN=$LDAP_BASE_DN does not exist here" >&2
            return 3 ;;    # could not check: our configuration, not their health
        34)
            echo "ldap-bind: invalid DN syntax in LDAP_BASE_DN or LDAP_BIND_DN" >&2
            return 3 ;;    # could not check: our configuration again
        124)
            echo "ldap-bind: no answer within ${LDAP_TIMEOUT}s" >&2
            return 3 ;;    # could not check: silence is not an answer
    esac

    case "$out" in
        *"Can't contact LDAP server"*)
            echo "ldap-bind: cannot contact $LDAP_URI (dead, filtered, or TLS refused)" >&2 ;;
        *"Strong(er) authentication required"*)
            echo "ldap-bind: the DC requires signing or TLS — use ldaps:// or LDAP_STARTTLS=1" >&2 ;;
        *)
            echo "ldap-bind: ldapsearch failed with LDAP result $code" >&2 ;;
    esac
    return 3            # could not check: an error we cannot attribute is not a verdict
}

surfactor_check check_ldap_bind
