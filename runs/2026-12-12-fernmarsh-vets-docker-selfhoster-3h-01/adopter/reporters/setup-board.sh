#!/usr/bin/env bash
# Idempotent: creates the five paths and their nodes, attaches the shared DNS node,
# sets a 180 s deadline on each node, tags them. Prints "node-name id" lines.
set -eu
H=${SURFACTOR_URL:-http://localhost:9090}
. /work/out/reporters/etc/surfactor.env     # SURFACTOR_WRITE_TOKEN
A=(-H "Authorization: Bearer $SURFACTOR_WRITE_TOKEN" -H 'Accept: application/json')
j() { python3 -I -c 'import sys,json;print(json.load(sys.stdin)["id"])'; }
path() { curl -sS "${A[@]}" -X POST $H/api/paths --data-urlencode "name=$1" --data-urlencode "description=$2" | j; }
node() { # pathid name description
  id=$(curl -sS "${A[@]}" -X POST $H/api/paths/$1/nodes --data-urlencode "name=$2" --data-urlencode "description=$3" | j)
  curl -sS "${A[@]}" -X PATCH -H 'Content-Type: application/json' -d '{"expect_every":180}' $H/api/nodes/$id >/dev/null
  echo "$2 $id" >&2; echo $id; }
attach() { curl -sS "${A[@]}" -X POST -d node_id=$2 $H/api/paths/$1/nodes >/dev/null; }

P1=$(path "Wi-Fi login" "Staff connecting to the clinic Wi-Fi with their own login")
P2=$(path "Email out" "Sending mail from Outlook / phones")
P3=$(path "Email in" "Reading mail")
P4=$(path "Booking page" "Intranet booking page used by reception")
P5=$(path "Domain login" "Logging in to PCs in the consulting rooms")

DNS=$(node $P1 "DNS answers" "dnsmasq 172.28.0.11 resolves intranet names. Resolver is the subject: silence = down.")
node $P1 "RADIUS accepts staff login" "eapol_test PEAP/MSCHAPv2 as labuser against 172.28.0.12 (RADIUS side only, no radio/AP)." >/dev/null
for p in $P2 $P3 $P4 $P5; do attach $p $DNS; done
node $P2 "Mail submission port 587" "TCP connect to mail.lab.test:587. Refusal = down." >/dev/null
node $P2 "SMTP AUTH accepted" "swaks AUTH LOGIN as labuser on 587 (no TLS yet)." >/dev/null
node $P3 "IMAP port 143" "TCP connect to imap.lab.test:143. Refusal = down." >/dev/null
node $P3 "IMAP login works" "labuser LOGIN + SELECT INBOX on 143." >/dev/null
node $P4 "Intranet TLS handshake" "nginx.lab.test:443 chain verifies against clinic CA (cert is short-lived)." >/dev/null
node $P4 "Booking front end answers" "GET https://nginx.lab.test/health contains 'nginx serving'." >/dev/null
node $P5 "Kerberos ticket issued" "kinit labuser@LAB.SURFACTOR.TEST against 172.28.0.10." >/dev/null
node $P5 "LDAPS bind and read" "svc-ldap bind on ldaps://dc.lab.surfactor.test (DC cert is Samba self-signed: not verified)." >/dev/null
