#!/usr/bin/env bash
# radius-8021x.sh — "would a laptop get onto the staff network right now?"
#
# radius-auth.sh sends a PAP Access-Request, which proves the server answers and
# reaches its identity store. It does not prove your 802.1X estate works: PEAP
# adds a TLS tunnel, a server certificate, an inner MSCHAPv2 exchange and a
# network policy that matches on things a PAP request never carries. eapol_test
# (from wpa_supplicant) is a supplicant with no radio — it does the entire EAP
# conversation over RADIUS and prints SUCCESS or FAILURE.
#
#   Demo-seed node: "RADIUS accepts auth" (Staff Wi-Fi stop 3)
#   Schedule:       every 5 min          expect_every: 900
#
# ── What it can conclude ────────────────────────────────────────────────────
#
#   up        SUCCESS — the full PEAP/MSCHAPv2 exchange completed and the
#             server sent Access-Accept. Certificate, tunnel, inner auth,
#             directory lookup and network policy all worked.
#   down      FAILURE, with RADIUS replies seen. The server took part in the
#             conversation and the authentication did not succeed. This
#             includes a server certificate our CA will not validate: a real
#             supplicant configured the same way refuses too, so nobody is
#             getting on the network, which is what the lamp is for.
#   unknown   No RADIUS reply at all; eapol_test missing; the config we were
#             given is unusable. See radius-auth.sh for why silence on UDP is
#             never `down` — a wrong shared secret and a dead server look
#             identical from here.
#
# ── What it CANNOT conclude ─────────────────────────────────────────────────
#
#   * Nothing about the wireless side. There is no radio, no AP, no association
#     and no 4-way handshake. It tests the RADIUS half of 802.1X only — an AP
#     with a dead uplink passes this check.
#   * Nothing about the certificate's identity unless you set DOT1X_CA_CERT.
#     Without it the probe accepts ANY server certificate, so it answers "does
#     an authentication succeed", not "is that the right server". Set the CA and
#     DOT1X_DOMAIN_SUFFIX_MATCH if you want the check to mean the second thing.
#   * Nothing about other EAP types. It tests the one you configure.
#
# ── The eapol_test config file ──────────────────────────────────────────────
#
# eapol_test wants a wpa_supplicant network block. Unless DOT1X_CONF names one,
# this script writes exactly this into a mode-600 file in a private temp dir and
# deletes it afterwards:
#
#     network={
#         ssid="$DOT1X_SSID"
#         key_mgmt=WPA-EAP
#         eap=$DOT1X_EAP                     # PEAP by default
#         identity="$DOT1X_USER"
#         anonymous_identity="$DOT1X_ANONYMOUS_IDENTITY"
#         password="$DOT1X_PASSWORD"
#         phase2="auth=$DOT1X_PHASE2"        # MSCHAPV2 by default
#         ca_cert="$DOT1X_CA_CERT"           # only when set
#         domain_suffix_match="$DOT1X_DOMAIN_SUFFIX_MATCH"   # only when set
#     }
#
# Point DOT1X_CONF at your own file for EAP-TLS (client certificate), for an
# altsubject_match, or for anything else this template does not carry — the
# script then passes it through untouched and reads only the verdict.
#
# ── Environment ─────────────────────────────────────────────────────────────
#
#   RADIUS_SERVER              required   RADIUS host or IP
#   RADIUS_PORT                1812       auth port
#   RADIUS_SECRET              required   shared secret for this NAS client
#   DOT1X_USER                 required   test account (unless DOT1X_CONF is set)
#   DOT1X_PASSWORD             required   its password (unless DOT1X_CONF is set)
#   DOT1X_CONF                 unset      your own wpa_supplicant config; used verbatim
#   DOT1X_EAP                  PEAP       outer EAP method
#   DOT1X_PHASE2               MSCHAPV2   inner method
#   DOT1X_ANONYMOUS_IDENTITY   anonymous  outer identity
#   DOT1X_SSID                 surfactor-probe
#   DOT1X_CA_CERT              unset      CA that must have signed the server cert
#   DOT1X_DOMAIN_SUFFIX_MATCH  unset      e.g. corp.example — pins the cert's name
#   DOT1X_TIMEOUT              15         seconds for the whole exchange
#   EAPOL_TEST_BIN             eapol_test path, for a cron PATH that has none
#
#   plus the reporter's own SURFACTOR_* variables — see ../CONTRACT.md.
#
# One wart worth knowing: eapol_test takes the shared secret with `-s` and has
# no file form for it, so it is visible in `ps` for the second or two the probe
# runs. radclient has `-S <file>` and radius-auth.sh uses it. If that matters in
# your estate, run this one on a host with `hidepid=2`, or prefer radius-auth.sh.
#
# Install: `apt install wpasupplicant` ships wpa_supplicant but usually NOT
# eapol_test — Debian and Ubuntu leave it out of the package. Build it from the
# wpa_supplicant source (`make eapol_test`), or take it from EPEL's
# wpa_supplicant-debug. The reporter says `unknown` until you do, which is correct:
# a probe you have not installed knows nothing about your network.
#
# The same test account rules as radius-auth.sh apply — read its header.
#
# crontab (the secrets come from a root-owned env file, never from this line):
#   */5 * * * * . /etc/surfactor.env && /opt/surfactor/reporters/bash/radius-8021x.sh || true

set -u
. "$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)/report.sh"

RADIUS_SERVER="${RADIUS_SERVER:-}"
RADIUS_PORT="${RADIUS_PORT:-1812}"
RADIUS_SECRET="${RADIUS_SECRET:-}"
DOT1X_USER="${DOT1X_USER:-}"
DOT1X_PASSWORD="${DOT1X_PASSWORD:-}"
DOT1X_CONF="${DOT1X_CONF:-}"
DOT1X_EAP="${DOT1X_EAP:-PEAP}"
DOT1X_PHASE2="${DOT1X_PHASE2:-MSCHAPV2}"
DOT1X_ANONYMOUS_IDENTITY="${DOT1X_ANONYMOUS_IDENTITY:-anonymous}"
DOT1X_SSID="${DOT1X_SSID:-surfactor-probe}"
DOT1X_CA_CERT="${DOT1X_CA_CERT:-}"
DOT1X_DOMAIN_SUFFIX_MATCH="${DOT1X_DOMAIN_SUFFIX_MATCH:-}"
DOT1X_TIMEOUT="${DOT1X_TIMEOUT:-15}"
EAPOL_TEST_BIN="${EAPOL_TEST_BIN:-eapol_test}"

# _r8021x_is_address HOST — true for a literal IPv4 or IPv6 address. Only has
# to separate "this is a name" from "this is an address".
_r8021x_is_address() {
    case "$1" in
        *:*)                          return 0 ;;   # IPv6 literal
        *[!0-9.]*)                    return 1 ;;   # has a letter
        [0-9]*.[0-9]*.[0-9]*.[0-9]*)  return 0 ;;   # dotted quad
        *)                            return 1 ;;
    esac
}

# write_supplicant_conf PATH — the template documented in the header.
write_supplicant_conf() {
    {
        printf 'network={\n'
        printf '    ssid="%s"\n' "$DOT1X_SSID"
        printf '    key_mgmt=WPA-EAP\n'
        printf '    eap=%s\n' "$DOT1X_EAP"
        printf '    identity="%s"\n' "$DOT1X_USER"
        printf '    anonymous_identity="%s"\n' "$DOT1X_ANONYMOUS_IDENTITY"
        printf '    password="%s"\n' "$DOT1X_PASSWORD"
        printf '    phase2="auth=%s"\n' "$DOT1X_PHASE2"
        [ -n "$DOT1X_CA_CERT" ] && printf '    ca_cert="%s"\n' "$DOT1X_CA_CERT"
        [ -n "$DOT1X_DOMAIN_SUFFIX_MATCH" ] &&
            printf '    domain_suffix_match="%s"\n' "$DOT1X_DOMAIN_SUFFIX_MATCH"
        printf '}\n'
    } >"$1"
}

# The check. Exit 0 up / 1 down / 2 degraded / 3 unknown — nothing else means
# anything, and anything else is treated as `unknown` by report.sh.
check_radius_8021x() {
    if [ -z "$RADIUS_SERVER" ] || [ -z "$RADIUS_SECRET" ]; then
        echo "radius-8021x: RADIUS_SERVER and RADIUS_SECRET must be set" >&2
        return 3    # could not check: we were not told where to authenticate
    fi
    if [ -z "$DOT1X_CONF" ] && { [ -z "$DOT1X_USER" ] || [ -z "$DOT1X_PASSWORD" ]; }; then
        echo "radius-8021x: set DOT1X_USER and DOT1X_PASSWORD, or DOT1X_CONF" >&2
        return 3    # could not check: we were not told who to authenticate as
    fi
    if [ -n "$DOT1X_CONF" ] && [ ! -r "$DOT1X_CONF" ]; then
        echo "radius-8021x: DOT1X_CONF=$DOT1X_CONF is not readable" >&2
        return 3    # could not check: the config we were pointed at is not there
    fi
    # A CA path that does not exist is OUR fault, and would otherwise surface as
    # a TLS failure — which this reporter reads as `down`. Catch it here instead.
    if [ -n "$DOT1X_CA_CERT" ] && [ ! -r "$DOT1X_CA_CERT" ]; then
        echo "radius-8021x: DOT1X_CA_CERT=$DOT1X_CA_CERT is not readable" >&2
        return 3    # could not check: we cannot validate anything without it
    fi
    if ! command -v "$EAPOL_TEST_BIN" >/dev/null 2>&1; then
        echo "radius-8021x: no eapol_test (build it from wpa_supplicant); set EAPOL_TEST_BIN if it is off PATH" >&2
        return 3    # could not check: the probe itself is not installed
    fi
    if ! command -v timeout >/dev/null 2>&1; then
        echo "radius-8021x: no timeout(1); refusing to hang" >&2
        return 3    # could not check: no way to bound the attempt
    fi

    local dir conf
    if [ -n "$DOT1X_CONF" ]; then
        dir=""
        conf="$DOT1X_CONF"
    else
        dir=$(umask 077 && mktemp -d) || {
            echo "radius-8021x: cannot create a private temp dir for the supplicant config" >&2
            return 3    # could not check: nowhere private to put the password
        }
        conf="$dir/eapol_test.conf"
        write_supplicant_conf "$conf"
    fi

    # eapol_test's -a takes an ADDRESS, not a name. Given a host name it does
    # not fail politely: wpa_init_conf hits `assert(0)` and the process dies on
    # SIGABRT (exit 134) with "Assertion `0' failed" and no RADIUS packet ever
    # sent. Found by reporters/lab on 2026-09-07, where RADIUS_SERVER was
    # radius.lab.test and every run came back unknown.
    #
    # So resolve it here. A name that will not resolve is `unknown` — we never
    # got to ask — which is the same rule the rest of this file follows.
    local addr="$RADIUS_SERVER"
    if ! _r8021x_is_address "$RADIUS_SERVER"; then
        addr=$(getent ahostsv4 "$RADIUS_SERVER" 2>/dev/null | awk '{print $1; exit}')
        if [ -z "$addr" ]; then
            echo "radius-8021x: cannot resolve $RADIUS_SERVER to an address" >&2
            return 3    # could not check: we never found the server
        fi
    fi

    local out code=0
    out=$(timeout "$(( DOT1X_TIMEOUT + 5 ))" "$EAPOL_TEST_BIN" \
              -c "$conf" -a "$addr" -p "$RADIUS_PORT" \
              -s "$RADIUS_SECRET" -r 0 -t "$DOT1X_TIMEOUT" 2>&1) || code=$?
    [ -n "$dir" ] && rm -rf -- "$dir"

    # eapol_test's output is not echoed: it contains the identity, the whole EAP
    # trace and, at higher verbosity, material nobody wants in cron mail.
    case "$out" in
        *SUCCESS*)
            echo "radius-8021x: $DOT1X_EAP/$DOT1X_PHASE2 SUCCESS against $RADIUS_SERVER"
            return 0 ;;    # up: the full exchange completed
    esac

    # Did the server take part at all? If it never replied we have no verdict
    # about the service, only about the silence — and silence is grey.
    #
    # Only markers of a RECEIVED packet count. "EAP-Message" was in this list
    # and had to come out: eapol_test dumps the attributes of the request it
    # SENDS, so the string is present in the trace of a run where nothing ever
    # answered ("Attribute 79 (EAP-Message) length=16"). Against a stopped
    # RADIUS server that made this reporter report `down` — a red lamp for a
    # server that might equally have been firewalled, or one this host is not
    # a configured NAS client of, which is exactly what the header above says
    # must never be red. Found by reporters/lab on 2026-09-07.
    case "$out" in
        *"Received RADIUS message"*|*"RADIUS message from"*)
            echo "radius-8021x: authentication FAILED against $RADIUS_SERVER (server replied; check the policy, the account or the server certificate)" >&2
            return 1 ;;    # down: it took part and refused
    esac

    if [ "$code" = "124" ]; then
        echo "radius-8021x: no RADIUS reply within ${DOT1X_TIMEOUT}s (dead server, dropped packets or a secret this NAS is not configured with)" >&2
    else
        echo "radius-8021x: eapol_test reached no verdict (exit $code); no RADIUS reply seen" >&2
    fi
    return 3            # could not check: silence is not an answer
}

surfactor_check check_radius_8021x
