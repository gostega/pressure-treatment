#!/usr/bin/env bash
# kinit-password.sh — "is the KDC issuing a ticket for a real user?"
#
# Password variant of the shipped bash/kerberos-kinit.sh (which needs a keytab;
# the clinic's account sheet issues a password only). Classification of kinit
# errors is copied from that file unchanged; only the credential source differs.
#
#   Node: "Kerberos ticket issued"   Schedule: every 60 s   expect_every: 180
#
#   up       TGT issued and visible in a private cache
#   down     KDC answered and refused (unknown principal, bad pre-auth, expired...)
#            NB: a changed/expired test-account password is also `down` — keep the account sound.
#   unknown  no KDC reached, clock skew, kinit missing, password missing, unclassified error
#
# Env: AD_PRINCIPAL (e.g. labuser@LAB.SURFACTOR.TEST), AD_PASSWORD (env only; fed to kinit on
#      stdin, never argv), KRB5_CONFIG (pin kdc=172.28.0.10), KRB_TIMEOUT (20).
set -u
LIB="${SURFACTOR_REPORT_LIB:-}"
for c in "$LIB" /opt/surfactor/reporters/bash/report.sh "$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)/report.sh"; do
  [ -n "$c" ] && [ -r "$c" ] && { . "$c"; found=1; break; }
done
[ -n "${found:-}" ] || { echo "kinit-password: cannot find report.sh (set SURFACTOR_REPORT_LIB)" >&2; exit 3; }
AD_PRINCIPAL="${AD_PRINCIPAL:-}"; AD_PASSWORD="${AD_PASSWORD:-}"; KRB_TIMEOUT="${KRB_TIMEOUT:-20}"
check_kinit_password() {
  [ -n "$AD_PRINCIPAL" ] && [ -n "$AD_PASSWORD" ] || { echo "kinit-password: AD_PRINCIPAL and AD_PASSWORD must be set" >&2; return 3; }
  command -v kinit >/dev/null 2>&1 && command -v klist >/dev/null 2>&1 || { echo "kinit-password: no kinit/klist" >&2; return 3; }
  command -v timeout >/dev/null 2>&1 || { echo "kinit-password: no timeout(1)" >&2; return 3; }
  local dir; dir=$(umask 077 && mktemp -d) || { echo "kinit-password: no private temp dir" >&2; return 3; }
  local cc="FILE:$dir/cc" out code=0
  out=$(printf '%s\n' "$AD_PASSWORD" | KRB5CCNAME="$cc" timeout "$KRB_TIMEOUT" kinit "$AD_PRINCIPAL" 2>&1) || code=$?
  if [ "$code" = 0 ]; then
    if KRB5CCNAME="$cc" klist -s 2>/dev/null; then echo "kinit-password: TGT issued for $AD_PRINCIPAL"; code=0
    else echo "kinit-password: kinit ok but no ticket cached" >&2; code=3; fi
    KRB5CCNAME="$cc" kdestroy -q >/dev/null 2>&1; rm -rf -- "$dir"; return "$code"
  fi
  rm -rf -- "$dir"
  case "$out" in
    *"Clock skew"*|*"clock skew"*) echo "kinit-password: clock skew — this host's time is wrong" >&2; return 3 ;;
    *"Cannot contact any KDC"*|*"Cannot resolve"*|*"unknown while getting initial credentials"*|*"Cannot find KDC"*|*"Connection refused"*|*"Network is unreachable"*|*"Server not found"*)
      echo "kinit-password: no KDC could be contacted" >&2; return 3 ;;
    *"Client not found in Kerberos database"*|*"Password incorrect"*|*"Preauthentication failed"*|*"Password has expired"*|*"Clients credentials have been revoked"*|*"Decrypt integrity check failed"*|*"KDC policy rejects request"*|*"Client's entry in database has expired"*)
      echo "kinit-password: the KDC refused $AD_PRINCIPAL (wrong/expired password, disabled or unknown account)" >&2; return 1 ;;
  esac
  [ "$code" = 124 ] && echo "kinit-password: no verdict within ${KRB_TIMEOUT}s" >&2 || echo "kinit-password: unclassified kinit failure (exit $code)" >&2
  return 3
}
surfactor_check check_kinit_password
