#!/usr/bin/env bash
# Creates the Fernmarsh paths/nodes on the board and sets deadlines. Safe to re-run
# (duplicate names answer 409 with the existing id). Prints "name<TAB>id".
# Usage: . /etc/fernmarsh/surfactor.env; bootstrap-board.sh   (needs SURFACTOR_URL, SURFACTOR_WRITE_TOKEN)
set -eu
H="${SURFACTOR_URL:?}"; A=(-H "Authorization: Bearer ${SURFACTOR_WRITE_TOKEN:?}" -H 'Accept: application/json' -H 'X-Reported-By: bootstrap')
J=(-H 'Content-Type: application/json')
declare -A NID
mkpath() { curl -s "${A[@]}" -X POST "$H/api/paths" --data-urlencode "name=$1" --data-urlencode "description=$2" | python3 -I -c 'import sys,json;print(json.load(sys.stdin)["id"])'; }
# node PATHID NAME DESC EXPECT  -> creates in path, or attaches if it exists
node() {
  local pid="$1" name="$2" desc="$3" exp="$4" out id
  if [ -n "${NID[$name]:-}" ]; then
    curl -s "${A[@]}" -X POST "$H/api/paths/$pid/nodes" -d "node_id=${NID[$name]}" >/dev/null; return
  fi
  out=$(curl -s "${A[@]}" -X POST "$H/api/paths/$pid/nodes" --data-urlencode "name=$name" --data-urlencode "description=$desc")
  id=$(printf '%s' "$out" | python3 -I -c 'import sys,json;print(json.load(sys.stdin)["id"])')
  NID[$name]=$id
  curl -s "${A[@]}" "${J[@]}" -X PATCH "$H/api/nodes/$id" -d "{\"expect_every\":$exp}" >/dev/null
  printf '%s\t%s\n' "$name" "$id"
}
DNS='Internal DNS answers'; DNSD='Internal DNS answers (dnsmasq)'
d_dns='dns-answer.sh against 172.28.0.11 asking mail.lab.test A, expect 172.28.0.13. DNS_SUBJECT=resolver: a silent resolver is this node'"'"'s failure (down); other nodes reach servers by name through it and go grey when it is silent. Every 60 s.'
p=$(mkpath 'Wi-Fi login' 'Staff PEAP/MSCHAPv2 login to the clinic Wi-Fi (RADIUS half only; no radio/AP is tested)')
node $p "$DNSD" "$d_dns" 180
node $p 'RADIUS accepts PEAP login' 'radius-8021x.sh (eapol_test) to radius.lab.test:1812 as labuser. Server certificate NOT pinned (RADIUS cert is not from the clinic CA), so this answers: does a login succeed. down = server replied and refused. no reply = grey. Every 60 s.' 180
p=$(mkpath 'Email out' 'Sending mail from Outlook/phones via Postfix submission 587 with SMTP AUTH')
node $p "$DNSD" "$d_dns" 180
node $p 'Mail host TCP 587 accepting' 'check-tcp-port.sh mail.lab.test 587 (bash rule: refused/timeout/no route = down; unresolvable name = unknown). Every 60 s.' 180
node $p 'SMTP AUTH accepted' 'smtp-auth.sh against mail.lab.test:587 as labuser, SMTP_STARTTLS=off because submission has no TLS yet (network.md). No connection/banner = unknown, refused login = down. Every 60 s.' 180
p=$(mkpath 'Email in' 'Reading mail over Dovecot IMAP 143')
node $p "$DNSD" "$d_dns" 180
node $p 'IMAP TCP 143 accepting' 'check-tcp-port.sh imap.lab.test 143 (bash rule). Every 60 s.' 180
node $p 'IMAP login opens inbox' 'imap_login.py to imap.lab.test:143 (IMAP_TLS=off, plaintext on 143 per network.md) as labuser, SELECT INBOX. Every 60 s.' 180
p=$(mkpath 'Booking page' 'https://nginx.lab.test/ booking page reception uses')
node $p "$DNSD" "$d_dns" 180
node $p 'Intranet TCP 443 accepting' 'check-tcp-port.sh nginx.lab.test 443 (bash rule). Every 60 s.' 180
node $p 'Intranet TLS verifies against clinic CA' 'tls-handshake.sh nginx.lab.test:443 with TLS_CA=company-ca.crt. Every 5 min.' 900
node $p 'Intranet certificate has time left' 'tls-expiry.sh nginx.lab.test:443, degraded at 14 days or fewer (the certificate is short-lived). Every 15 min.' 2700
node $p 'Booking page serving' 'http-content.sh https://nginx.lab.test/health must contain "nginx serving" (verified with clinic CA). Every 60 s.' 180
p=$(mkpath 'Domain login' 'Logging in to consulting-room PCs: Kerberos and LDAPS on the domain controller')
node $p "$DNSD" "$d_dns" 180
node $p 'DC name resolves only to the DC' 'dc-name-clean.sh: dc.lab.surfactor.test must resolve to 172.28.0.10 only; extra addresses = degraded (dnsmasq currently also returns 10.10.30.10). Every 5 min.' 900
node $p 'DC TCP 88 accepting' 'check-tcp-port.sh 172.28.0.10 88 (by address so it is independent of the stray DNS record). Every 60 s.' 180
node $p 'Kerberos ticket issued' 'kinit-password.sh: real TGT for labuser@LAB.SURFACTOR.TEST from KDC 172.28.0.10 (own krb5.conf). Password-based copy of kerberos-kinit.sh (no keytab was issued). Every 60 s.' 180
node $p 'DC LDAPS bind and read' 'ldap-bind.sh ldaps://172.28.0.10:636 as svc-ldap, base DC=lab,DC=surfactor,DC=test. Cert is Samba self-generated, so LDAPTLS_REQCERT=never (unverified TLS, checks service not identity). Every 60 s.' 180
