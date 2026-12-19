#!/usr/bin/env bash
# Usage: check.sh <check-name>   — runs one shipped reporter with Fernmarsh settings; reports to the board.
set -u
D=/work/out/reporters; L=$D/lib
. $D/fernmarsh.env
export SURFACTOR_URL SURFACTOR_WRITE_TOKEN SURFACTOR_REPORTED_BY=admin-box-cron
export SURFACTOR_TIMEOUT=5
CA=$D/company-ca.crt
case "${1:-}" in
 dns)      SURFACTOR_NODE=$N_DNS DNS_SERVER=172.28.0.11 DNS_NAME=radius.lab.test DNS_EXPECT=172.28.0.12 DNS_SUBJECT=resolver exec $L/bash/dns-answer.sh;;
 dns-dc)   SURFACTOR_NODE=$N_D0  DNS_SERVER=172.28.0.11 DNS_NAME=dc.lab.surfactor.test DNS_EXPECT=172.28.0.10 DNS_SUBJECT=resolver exec $L/bash/dns-answer.sh;;
 wifi)     SURFACTOR_NODE=$N_WIFI RADIUS_SERVER=172.28.0.12 RADIUS_SECRET=$RADIUS_SECRET DOT1X_USER=labuser DOT1X_PASSWORD=$LAB_PASSWORD exec $L/bash/radius-8021x.sh;;
 smtp-port) SURFACTOR_NODE=$N_O1 exec $L/bash/check-tcp-port.sh mail.lab.test 587;;
 smtp-auth) SURFACTOR_NODE=$N_O2 SMTP_HOST=mail.lab.test SMTP_USER=labuser SMTP_PASSWORD=$LAB_PASSWORD SMTP_STARTTLS=off exec $L/bash/smtp-auth.sh;;
 imap-port) SURFACTOR_NODE=$N_I1 exec $L/bash/check-tcp-port.sh imap.lab.test 143;;
 imap-login) SURFACTOR_NODE=$N_I2 IMAP_HOST=imap.lab.test IMAP_USER=labuser IMAP_PASSWORD=$LAB_PASSWORD IMAP_TLS=off exec python3 -I $L/python/imap_login.py;;
 tls)      SURFACTOR_NODE=$N_B1 TLS_HOST=nginx.lab.test TLS_CA=$CA exec $L/bash/tls-handshake.sh;;
 booking)  SURFACTOR_NODE=$N_B2 HTTP_CA=$CA HTTP_EXPECT_STRING='nginx serving' exec $L/bash/http-content.sh https://nginx.lab.test/health;;
 kerberos) SURFACTOR_NODE=$N_D1 KRB5_CONFIG=$D/krb5.conf AD_PRINCIPAL=labuser@LAB.SURFACTOR.TEST AD_KEYTAB=$D/secrets/labuser.keytab exec $L/bash/kerberos-kinit.sh;;
 ldaps)    SURFACTOR_NODE=$N_D2 LDAPTLS_REQCERT=never LDAP_URI=ldaps://172.28.0.10 LDAP_BIND_DN=svc-ldap@lab.surfactor.test LDAP_BIND_PASSWORD=$LAB_PASSWORD LDAP_BASE_DN=DC=lab,DC=surfactor,DC=test exec $L/bash/ldap-bind.sh;;
 *) echo "unknown check" >&2; exit 3;;
esac
