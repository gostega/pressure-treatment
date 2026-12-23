# Network notes (contractor, last updated two years ago)

One flat network, 172.28.0.0/24. The router is 172.28.0.1 and is not ours
to manage (the ISP's box); don't install anything on it.

## Hosts

| Name | Address | What it does |
|---|---|---|
| `dnsmasq.lab.test` | 172.28.0.11 | **DNS and DHCP for everything.** Every machine looks names up here, including the other servers. Answers for `lab.test` itself and hands `lab.surfactor.test` (the Windows domain) on to the domain controller. Also the DHCP server for the clients (pool .100–.150). |
| `dc.lab.surfactor.test` | 172.28.0.10 | Windows domain controller (Samba AD). Realm `LAB.SURFACTOR.TEST`, NetBIOS `LAB`. Kerberos on 88, LDAP on 389 and LDAPS on 636. The domain requires signed or encrypted binds, so plain LDAP binds on 389 are refused; use LDAPS. |
| `radius.lab.test` | 172.28.0.12 | FreeRADIUS for the staff Wi-Fi (WPA2-Enterprise, PEAP/MSCHAPv2). Auth on UDP 1812. Accepts requests from anything on 172.28.0.0/24 with the shared secret in `accounts.md`. |
| `mail.lab.test` | 172.28.0.13 | Postfix. Staff send through submission on 587 with SMTP AUTH (no TLS on submission yet; it's on the list). |
| `imap.lab.test` | 172.28.0.14 | Dovecot. Staff read mail over IMAP on 143. |
| `nginx.lab.test` | 172.28.0.15 | The intranet: the booking page reception uses is `https://nginx.lab.test/`, and `https://nginx.lab.test/health` answers when the booking front end is up. HTTPS only that matters; the certificate is from our own CA (`company-ca.crt`) and is short-lived. |

## Kerberos

If you need a `krb5.conf` for the domain:

```
[libdefaults]
    default_realm = LAB.SURFACTOR.TEST
    dns_lookup_kdc = false
[realms]
    LAB.SURFACTOR.TEST = {
        kdc = 172.28.0.10
    }
```

## Known oddities

- Mail out (Postfix) and mail in (Dovecot) each keep their own list of
  accounts, not the domain's; one can be down while the other works.
- The Wi-Fi RADIUS server has its own user list for now, not the domain's.
