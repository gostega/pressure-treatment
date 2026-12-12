#!/usr/bin/env bash
# kerberos-kinit.sh — "is a KDC actually issuing tickets?"
#
# Not "is 88/tcp open". A domain controller with a stopped KDC service, a
# replication-broken account database or a machine account that has lost its
# password all answer a port check. This reporter asks for a real ticket-granting
# ticket with a keytab and reads the answer.
#
#   Demo-seed node: "Active Directory: Kerberos ticket issued"
#                   (Staff sign-in stop 5, File shares stop 4, HR self-service stop 4)
#   Schedule:       every 5 min          expect_every: 900
#
# ── What it can conclude ────────────────────────────────────────────────────
#
#   up        kinit got a TGT for our principal, and klist can see it. The KDC
#             is running, it found the principal, the keys still match and the
#             clocks agree. That is the whole authentication front door.
#   down      the KDC answered and refused: principal unknown, pre-auth failed,
#             key out of date, account disabled, locked or expired. Something
#             changed in the directory and logons using it will fail too.
#   unknown   no KDC could be contacted; kinit is not installed; the keytab is
#             missing or unreadable; clock skew (see below).
#
# ── What it CANNOT conclude, and why an unreachable KDC is not `down` ───────
#
# "Cannot contact any KDC" from this host means the DNS SRV lookup failed, or a
# route or firewall is in the way, or the DC is gone — and we cannot tell which
# from here. On a surfactor board those upstream causes have their own stops
# ("Internal DNS answers", "Core switch stack forwarding", "Core router
# reachable"), and turning our own network failure into a red lamp on the
# DIRECTORY node would blame Active Directory for a switch. That is `unknown`,
# and the path still breaks at the stop that is really broken.
#
# Clock skew is the same argument pointed at ourselves: KRB_AP_ERR_SKEW says the
# KDC is alive and healthy and that THIS host's clock is wrong. Reporting the
# directory down because our NTP died would be a false positive with the
# evidence sitting right there in the error. `unknown`, and fix the clock.
#
# It also proves nothing about LDAP (see ldap-bind.sh), about replication
# between DCs (see powershell/Check-AdReplication.ps1), or about any principal
# other than the one in the keytab.
#
# ── The keytab ──────────────────────────────────────────────────────────────
#
# Make a dedicated principal for the probe rather than reusing the host keytab:
#
#     # on a DC, or with RSAT:
#     ktpass -princ surfactor-probe@CORP.EXAMPLE -mapuser CORP\surfactor-probe \
#            -pass * -crypto AES256-SHA1 -ptype KRB5_NT_PRINCIPAL -out probe.keytab
#     # or, from a domain-joined Linux host:
#     adcli create-user surfactor-probe --domain corp.example
#
# Then `chown root:root probe.keytab && chmod 600 probe.keytab`. A keytab is a
# password in a file; treat it like one. If the account's keys are rotated
# without regenerating the keytab this reporter reports `down` — correctly, in that
# those keys no longer work, but it will be your change and not an outage, so
# rotate the keytab in the same change.
#
# The probe never touches anyone's real credential cache: it points KRB5CCNAME
# at a private file in a temp dir and destroys it afterwards.
#
# ── Environment ─────────────────────────────────────────────────────────────
#
#   AD_PRINCIPAL   required   e.g. surfactor-probe@CORP.EXAMPLE
#   AD_KEYTAB      required   path to its keytab, mode 600
#   AD_REALM       unset      Kerberos realm, UPPERCASE; only needed if the
#                             principal is given without one
#   KRB5_CONFIG    unset      standard krb5 variable, honoured as-is — point it
#                             at a probe-specific krb5.conf to pin the KDC
#   KRB_TIMEOUT    20         seconds for the whole exchange
#   KINIT_BIN      kinit      path, for a cron PATH that has none
#   KLIST_BIN      klist      path
#   KDESTROY_BIN   kdestroy   path
#
#   plus the reporter's own SURFACTOR_* variables — see ../CONTRACT.md.
#
# Install: `apt install krb5-user` / `dnf install krb5-workstation`.
#
# crontab:
#   */5 * * * * . /etc/surfactor.env && /opt/surfactor/reporters/bash/kerberos-kinit.sh || true

set -u
. "$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)/report.sh"

AD_PRINCIPAL="${AD_PRINCIPAL:-}"
AD_KEYTAB="${AD_KEYTAB:-}"
AD_REALM="${AD_REALM:-}"
KRB_TIMEOUT="${KRB_TIMEOUT:-20}"
KINIT_BIN="${KINIT_BIN:-kinit}"
KLIST_BIN="${KLIST_BIN:-klist}"
KDESTROY_BIN="${KDESTROY_BIN:-kdestroy}"

# The check. Exit 0 up / 1 down / 2 degraded / 3 unknown — nothing else means
# anything, and anything else is treated as `unknown` by report.sh.
check_kerberos_ticket() {
    if [ -z "$AD_PRINCIPAL" ] || [ -z "$AD_KEYTAB" ]; then
        echo "kerberos-kinit: AD_PRINCIPAL and AD_KEYTAB must be set" >&2
        return 3    # could not check: we were not told who to be
    fi
    if [ ! -r "$AD_KEYTAB" ]; then
        echo "kerberos-kinit: keytab $AD_KEYTAB is missing or unreadable by $(id -un)" >&2
        return 3    # could not check: our own credential is not there
    fi
    if ! command -v "$KINIT_BIN" >/dev/null 2>&1 ||
       ! command -v "$KLIST_BIN" >/dev/null 2>&1; then
        echo "kerberos-kinit: no kinit/klist (apt install krb5-user); set KINIT_BIN/KLIST_BIN if off PATH" >&2
        return 3    # could not check: the probe itself is not installed
    fi
    if ! command -v timeout >/dev/null 2>&1; then
        echo "kerberos-kinit: no timeout(1); refusing to hang" >&2
        return 3    # could not check: no way to bound the attempt
    fi

    local principal="$AD_PRINCIPAL"
    case "$principal" in
        *@*) : ;;
        *) [ -n "$AD_REALM" ] && principal="$principal@$AD_REALM" ;;
    esac

    local dir
    dir=$(umask 077 && mktemp -d) || {
        echo "kerberos-kinit: cannot create a private temp dir for the ticket cache" >&2
        return 3    # could not check: nowhere private to put a TGT
    }
    local code=0
    kinit_attempt "$dir/ccache" "$principal" || code=$?
    rm -rf -- "$dir"
    return "$code"
}

# Split out only so the private ccache is removed on every path out.
kinit_attempt() {
    local ccache="FILE:$1" principal="$2"
    local out code=0

    out=$(KRB5CCNAME="$ccache" timeout "$KRB_TIMEOUT" \
              "$KINIT_BIN" -k -t "$AD_KEYTAB" "$principal" 2>&1) || code=$?

    if [ "$code" = "0" ]; then
        # kinit said yes; make the claim testable rather than trusting an exit
        # code — klist -s is silent and exits 0 only if a live TGT is there.
        if KRB5CCNAME="$ccache" "$KLIST_BIN" -s 2>/dev/null; then
            echo "kerberos-kinit: TGT issued for $principal"
            code=0
        else
            echo "kerberos-kinit: kinit succeeded but no ticket is in the cache" >&2
            code=3    # could not check: we cannot tell what just happened
        fi
        command -v "$KDESTROY_BIN" >/dev/null 2>&1 &&
            KRB5CCNAME="$ccache" "$KDESTROY_BIN" -q >/dev/null 2>&1
        return "$code"
    fi

    # Failures, sorted by who they are actually about. The KDC answering "no" is
    # a check that ran; everything else is a check that could not run.
    case "$out" in
        *"Clock skew"*|*"clock skew"*)
            echo "kerberos-kinit: clock skew — THIS host's time is wrong, not the KDC" >&2
            return 3 ;;
        *"Cannot contact any KDC"*|*"Cannot resolve"*|*"unknown while getting initial credentials"*|\
        *"Cannot find KDC"*|*"Connection refused"*|*"Network is unreachable"*|*"Server not found"*)
            echo "kerberos-kinit: no KDC could be contacted (DNS, routing or firewall — see the upstream stops)" >&2
            return 3 ;;
        *"Client not found in Kerberos database"*|*"Preauthentication failed"*|\
        *"Password has expired"*|*"Clients credentials have been revoked"*|\
        *"key table entry not found"*|*"Key table entry not found"*|\
        *"Decrypt integrity check failed"*|*"KDC policy rejects request"*|\
        *"Client's entry in database has expired"*)
            echo "kerberos-kinit: the KDC refused $principal — the account or its keys are no longer usable" >&2
            return 1 ;;   # down: it answered, and the answer was no
    esac

    if [ "$code" = "124" ]; then
        echo "kerberos-kinit: kinit did not finish within ${KRB_TIMEOUT}s" >&2
    else
        echo "kerberos-kinit: kinit failed (exit $code) with an error this reporter does not classify" >&2
    fi
    return 3            # could not check: an error we cannot attribute is not a verdict
}

surfactor_check check_kerberos_ticket
