#!/usr/bin/env bash
# ad-testjoin.sh — "is THIS host's domain join still good?"
#
# The Linux half of the secure-channel check (Windows: Check-AdSecureChannel.ps1).
# A machine account's password rotates every 30 days by default; a restored
# snapshot, a cloned VM or a clock that ran backwards can leave a host holding a
# password the directory no longer accepts. Nothing tells you until someone tries
# to log in, or an SSSD-backed sudo stops working at 07:55.
#
# `adcli testjoin` authenticates as the machine account with the host keytab and
# reports whether the join is valid.
#
#   Demo-seed node: no seeded node — this one is per-host. Make a node named for
#                   the host ("app01 domain join") and give it its own lamp; the
#                   seeded directory nodes are about the DIRECTORY, and a broken
#                   join on one server is not an Active Directory outage.
#   Schedule:       hourly              expect_every: 7200
#
# ── What it can conclude ────────────────────────────────────────────────────
#
#   up        the machine account authenticated. This host's join works, right
#             now, against a DC it could reach.
#   down      the directory refused the machine account: the join is broken and
#             everything on this host that depends on it will fail. Re-join with
#             `adcli join --domain=…` (or `realm join`).
#   unknown   no DC reachable, adcli not installed, no host keytab readable.
#
# ── What it CANNOT conclude ─────────────────────────────────────────────────
#
# Nothing about the directory's health — it is a statement about ONE host. If
# every host's join lamp goes red at once you are looking at Active Directory,
# but that is you reading the board, not this reporter claiming it. And nothing
# about SSSD, nsswitch or PAM: the join can be valid while name resolution for
# users is broken. Check `id <a domain user>` separately if that is the question.
#
# ── Environment ─────────────────────────────────────────────────────────────
#
#   AD_DOMAIN      unset      DNS domain, e.g. corp.example. Defaults to the
#                             realm adcli discovers from the host's own config.
#   AD_KEYTAB      unset      host keytab; defaults to /etc/krb5.keytab
#   AD_TESTJOIN_TIMEOUT  20   seconds
#   ADCLI_BIN      adcli      path, for a cron PATH that has none
#
#   plus the reporter's own SURFACTOR_* variables — see ../CONTRACT.md.
#
# Runs as root, or as a user that can read the host keytab. Install:
# `apt install adcli` / `dnf install adcli`. Where adcli is unavailable,
# `net ads testjoin -P` (Samba) answers the same question; this reporter does not
# wrap it because its output is far less stable to parse.
#
# crontab:
#   17 * * * * . /etc/surfactor.env && /opt/surfactor/reporters/bash/ad-testjoin.sh || true

set -u
. "$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)/report.sh"

AD_DOMAIN="${AD_DOMAIN:-}"
AD_KEYTAB="${AD_KEYTAB:-}"
AD_TESTJOIN_TIMEOUT="${AD_TESTJOIN_TIMEOUT:-20}"
ADCLI_BIN="${ADCLI_BIN:-adcli}"

# The check. Exit 0 up / 1 down / 2 degraded / 3 unknown — nothing else means
# anything, and anything else is treated as `unknown` by report.sh.
check_ad_testjoin() {
    if ! command -v "$ADCLI_BIN" >/dev/null 2>&1; then
        echo "ad-testjoin: no adcli (apt install adcli); set ADCLI_BIN if it is off PATH" >&2
        return 3    # could not check: the probe itself is not installed
    fi
    if ! command -v timeout >/dev/null 2>&1; then
        echo "ad-testjoin: no timeout(1); refusing to hang" >&2
        return 3    # could not check: no way to bound the attempt
    fi
    local keytab="${AD_KEYTAB:-/etc/krb5.keytab}"
    if [ ! -r "$keytab" ]; then
        echo "ad-testjoin: host keytab $keytab is missing or unreadable by $(id -un)" >&2
        return 3    # could not check: our own credential is not there
    fi

    local -a cmd=("$ADCLI_BIN" testjoin)
    [ -n "$AD_DOMAIN" ] && cmd+=("--domain=$AD_DOMAIN")
    [ -n "$AD_KEYTAB" ] && cmd+=("--host-keytab=$AD_KEYTAB")

    local out code=0
    out=$(timeout "$AD_TESTJOIN_TIMEOUT" "${cmd[@]}" 2>&1) || code=$?

    if [ "$code" = "0" ]; then
        echo "ad-testjoin: the machine account still authenticates${AD_DOMAIN:+ against $AD_DOMAIN}"
        return 0        # up
    fi

    case "$out" in
        *"Couldn't lookup domain"*|*"Couldn't find a domain controller"*|\
        *"Cannot contact any KDC"*|*"No such domain"*|*"Failed to lookup"*)
            echo "ad-testjoin: no domain controller could be found from this host (DNS or routing)" >&2
            return 3 ;;   # could not check: an upstream fault, not a join fault
        *"Couldn't authenticate as machine account"*|*"Preauthentication failed"*|\
        *"Client not found in Kerberos database"*|*"not found in keytab"*|\
        *"Invalid credentials"*)
            echo "ad-testjoin: the domain refused this machine account — the join is broken; re-join" >&2
            return 1 ;;   # down: it answered, and the answer was no
    esac

    if [ "$code" = "124" ]; then
        echo "ad-testjoin: adcli did not finish within ${AD_TESTJOIN_TIMEOUT}s" >&2
    else
        echo "ad-testjoin: adcli failed (exit $code) with an error this reporter does not classify" >&2
    fi
    return 3            # could not check: an error we cannot attribute is not a verdict
}

surfactor_check check_ad_testjoin
