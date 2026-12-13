#!/usr/bin/env bash
# Creates the five paths and their nodes (idempotent: 409 returns existing id). Writes ids to nodes.env
set -eu
. /work/out/reporters.env
H=$SURFACTOR_URL
A=(-H "Authorization: Bearer $SURFACTOR_WRITE_TOKEN" -H 'Accept: application/json')
mkpath(){ curl -s -X POST $H/api/paths "${A[@]}" -d name="$1" -d description="$2" | python3 -I -c 'import sys,json;print(json.load(sys.stdin)["id"])'; }
mknode(){ curl -s -X POST $H/api/paths/$1/nodes "${A[@]}" -d name="$2" -d description="$3" | python3 -I -c 'import sys,json;print(json.load(sys.stdin)["id"])'; }
attach(){ curl -s -o /dev/null -X POST $H/api/paths/$1/nodes "${A[@]}" -d node_id=$2; }
P1=$(mkpath "1 Wi-Fi login" "Staff Wi-Fi: RADIUS PEAP login"); P2=$(mkpath "2 Email out" "Sending mail (Postfix 587)")
P3=$(mkpath "3 Email in" "Reading mail (Dovecot IMAP)"); P4=$(mkpath "4 Booking page" "Intranet booking page (nginx)")
P5=$(mkpath "5 Domain login" "PC logins (Samba AD)")
DNS=$(mknode $P1 "DNS answers (dnsmasq)" "dnsmasq.lab.test resolves clinic names")
W=$(mknode $P1 "Wi-Fi: RADIUS accepts PEAP login" "eapol_test as labuser")
attach $P2 $DNS; attach $P3 $DNS; attach $P4 $DNS; attach $P5 $DNS
O1=$(mknode $P2 "Mail out: port 587 open" "tcp"); O2=$(mknode $P2 "Mail out: SMTP login accepted" "swaks AUTH")
I1=$(mknode $P3 "Mail in: port 143 open" "tcp"); I2=$(mknode $P3 "Mail in: IMAP login works" "imap login+select")
B1=$(mknode $P4 "Booking: TLS certificate verifies" "against clinic CA"); B2=$(mknode $P4 "Booking: page serving" "/health content")
D0=$(mknode $P5 "DNS answers for domain zone" "dnsmasq forwards lab.surfactor.test")
D1=$(mknode $P5 "Domain: Kerberos ticket issued" "kinit labuser"); D2=$(mknode $P5 "Domain: LDAPS bind works" "svc-ldap")
cat > /work/out/deploy/nodes.env <<EOT
N_DNS=$DNS
N_WIFI=$W
N_O1=$O1
N_O2=$O2
N_I1=$I1
N_I2=$I2
N_B1=$B1
N_B2=$B2
N_D0=$D0
N_D1=$D1
N_D2=$D2
EOT
cat /work/out/deploy/nodes.env
