# Accounts IT uses for testing and monitoring

These exist so checks can log in like a member of staff would. They have no
privileges beyond that.

| Account | Password | Use it for |
|---|---|---|
| `labuser` (domain account `labuser@LAB.SURFACTOR.TEST`) | `LabPassw0rd!` | Wi-Fi (RADIUS) test logins, sending mail through 587, reading mail over IMAP, Kerberos tickets |
| `svc-ldap@lab.surfactor.test` | `LabPassw0rd!` | read-only LDAP lookups against the domain controller over LDAPS |

RADIUS shared secret for monitoring clients on 172.28.0.0/24: `labtesting123`.

Mailbox: `labuser@lab.test`.
