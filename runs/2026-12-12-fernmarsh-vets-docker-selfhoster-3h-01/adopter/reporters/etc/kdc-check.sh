#!/usr/bin/env bash
# Kerberos ticket check using the monitoring account's password (no keytab).
# exit 0 ticket issued, 1 KDC refused us, 3 could not check.
export KRB5_CONFIG=/work/out/reporters/etc/krb5.conf
export KRB5CCNAME=$(mktemp -u /tmp/krb5cc_surf.XXXXXX)
trap 'rm -f "$KRB5CCNAME"' EXIT
out=$(printf '%s\n' "$AD_PASSWORD" | timeout 20 kinit "$AD_PRINCIPAL" 2>&1); rc=$?
[ $rc -eq 0 ] && { echo "kdc-check: ticket issued for $AD_PRINCIPAL"; exit 0; }
echo "kdc-check: $out" >&2
case "$out" in
  *"Preauthentication failed"*|*"Password incorrect"*|*"Client not found"*|*"Clients credentials have been revoked"*|*"Password has expired"*|*"Client's credentials"*) exit 1;;
  *) exit 3;;
esac
