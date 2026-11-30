# Asset register — servers

Kept by the practice manager for the insurer and the annual audit. Every
server carries its asset tag on a label on the front panel; quote the tag
when you raise a ticket or call the contractor about one.

All six live in the comms cabinet behind reception and run as virtual
machines on the one host there. Addresses are fixed (outside the DHCP
pool).

| Asset tag | Host | Address | What it does | Owner |
|---|---|---|---|---|
| FMV-SRV-01 | `dnsmasq.lab.test` | 172.28.0.11 | Name lookups (DNS) and address handout (DHCP) for the whole clinic | IT (contractor) |
| FMV-SRV-02 | `dc.lab.surfactor.test` | 172.28.0.10 | Windows domain controller: staff accounts and PC logins | IT (contractor) |
| FMV-SRV-03 | `radius.lab.test` | 172.28.0.12 | Staff Wi-Fi login | IT (contractor) |
| FMV-SRV-04 | `mail.lab.test` | 172.28.0.13 | Outgoing mail | Practice manager |
| FMV-SRV-05 | `imap.lab.test` | 172.28.0.14 | Mailboxes (reading mail) | Practice manager |
| FMV-SRV-06 | `nginx.lab.test` | 172.28.0.15 | Intranet, including the reception booking page | Head receptionist |

"Owner" is who decides about the service (who may be told it is down, who
signs off changes), not who fixes it; the contractor fixes all of them.

## Disposals

None yet. When a server is retired, strike its row through and keep it: the
tag is never reused.
