#!/usr/bin/env bash
# usage: run-check.sh <node-id> <check> ; called from cron (minimal env).
set -u
D=/work/out/reporters; L=$D/lib
export PATH=/usr/local/bin:/usr/bin:/bin:/usr/sbin:/sbin
. $D/etc/surfactor.env
export SURFACTOR_URL SURFACTOR_WRITE_TOKEN SURFACTOR_NODE=$1 SURFACTOR_REPORTED_BY=fm-admin-box SURFACTOR_CHECK_TIMEOUT=30
CA=/work/company/company-ca.crt
case $2 in
 dns)   export DNS_SERVER=172.28.0.11 DNS_NAME=nginx.lab.test DNS_EXPECT=172.28.0.15 DNS_SUBJECT=resolver; exec $L/report.sh $L/dns-answer.sh;;
 radius) set -a; . $D/etc/checks.env; set +a; exec $L/report.sh $L/radius-8021x.sh;;
 tcp587) exec $L/report.sh $L/check-tcp-port.sh mail.lab.test 587;;
 smtpauth) export SMTP_HOST=mail.lab.test SMTP_USER=labuser@lab.test SMTP_PASSWORD='LabPassw0rd!' SMTP_STARTTLS=off; exec $L/report.sh $L/smtp-auth.sh;;
 tcp143) exec $L/report.sh $L/check-tcp-port.sh imap.lab.test 143;;
 imap) export IMAP_HOST=imap.lab.test IMAP_PORT=143 IMAP_TLS=off IMAP_USER=labuser IMAP_PASSWORD='LabPassw0rd!'; exec $L/report.sh python3 -I $L/imap_login.py;;
 tls)   export TLS_HOST=nginx.lab.test TLS_CA=$CA; exec $L/report.sh $L/tls-handshake.sh;;
 http)  export HTTP_URL=https://nginx.lab.test/health HTTP_CA=$CA HTTP_EXPECT_STRING='nginx serving'; exec $L/report.sh $L/http-content.sh;;
 krb)   export AD_PRINCIPAL=labuser@LAB.SURFACTOR.TEST AD_PASSWORD='LabPassw0rd!'; exec $L/report.sh $D/etc/kdc-check.sh;;
 ldap)  export LDAPTLS_REQCERT=never LDAP_URI=ldaps://dc.lab.surfactor.test LDAP_BIND_DN=svc-ldap@lab.surfactor.test LDAP_BIND_PASSWORD='LabPassw0rd!' LDAP_BASE_DN='DC=lab,DC=surfactor,DC=test'; exec $L/report.sh $L/ldap-bind.sh;;
 *) echo "unknown check $2" >&2; exit 3;;
esac
