# Fernmarsh Vets: status board for ticket 0412

## What I got
A surfactor v0.10.0 board is running on the admin box at `http://<admin box>:9090` (listening on all interfaces; it is currently a `nohup` process, not a service). A write token is set. Reads are open, so reception can look, and the board renders read-only. I confirmed that unauthenticated and wrong-token writes get 401.

Each of the ticket's five services is a path. The first stop on every path is the shared **Internal DNS answers** node, because every other server is reached by name through dnsmasq.

| Path | Stops (chain order) |
|---|---|
| Wi-Fi login | DNS → RADIUS accepts a real PEAP/MSCHAPv2 login |
| Email out | DNS → TCP 587 → SMTP AUTH accepted |
| Email in | DNS → TCP 143 → IMAP login opens the inbox |
| Booking page | DNS → TCP 443 → TLS verifies against clinic CA → certificate has time left → `/health` content |
| Domain login | DNS → DC name resolves only to the DC → TCP 88 → Kerberos ticket issued → LDAPS bind and read |

That is 14 nodes. All of them have a check, a deadline (`expect_every` of 180, 900 or 2700, which is three times the interval) and a reporting cron line. I ran every check by hand first. I then installed `/work/out/reporters/crontab` into the admin user's crontab and saw all 14 report through cron. I also forced one node down: the Domain login path went red with the break at the Kerberos stop, and cron restored it within a minute.

- Shipped reporters used as they are: dns-answer, radius-8021x, check-tcp-port, imap_login, tls-handshake, tls-expiry, http-content, ldap-bind.
- Shipped but patched in a local copy: `smtp-auth.sh` (issue 01).
- Written by me: `kinit-password.sh` and `dc-name-clean.sh`.
- Also in `/work/out/reporters/`: `bootstrap-board.sh`, which recreates the board.
- Secrets live only in `/work/run/fernmarsh.env`, mode 600, never in the crontab.

**Checks I trust, and why.** I tested the failure side as well as the happy path.
- A bad password gives `down` for IMAP, SMTP (after the patch), RADIUS, LDAP and Kerberos.
- A closed port gives `down`.
- An unresolvable name, a dead KDC, a wrong RADIUS secret and an unreachable mail host give grey, not red.
- The failure side is only exercised against bad inputs. I could not stop the clinic's real services, so no real outage has been seen on this board.

## What the board shows today (real findings for the clinic)
1. **Booking page is amber.** The intranet certificate expires on **2026-12-16**, about 3 days from now, and is described as short-lived. If nobody renews it, the TLS and content stops go red and reception loses the page. Renew it, and find out what renews it.
2. **Domain login is amber.** dnsmasq (FMV-SRV-01) answers `dc.lab.surfactor.test` with 172.28.0.10 and also with a stale **10.10.30.10** that nothing answers on. A PC that tries the stale address first may log in slowly or fail intermittently. This is a clinic fault, not the tool's.
3. The RADIUS and DC certificates are not from the clinic CA. The DC uses Samba's auto-generated certificate, and RADIUS has some other certificate. Wi-Fi laptops that validate the server certificate against the clinic CA would reject RADIUS. I couldn't check what the laptops are set to.

## What I'd tell my director
- Surfactor can do this job. It does the "where is the break" part well: the chain order puts the fault at a named stop, and the shared DNS stop shows when DNS takes everything down. It is one binary plus SQLite plus cron, with no subscription.
- It is **not leave-and-forget yet**, and the gaps are specific:
  - Two of the shipped checks gave wrong verdicts out of the box. A refused SMTP login reads grey (issue 01). A Kerberos check needs a keytab we don't have (02).
  - Several other defaults only work after fixes found by testing (03, 04, 05).
  - There is no cron wrapper in the release, although small estates use cron (06).
  - A dead check host leaves the board green or red, never amber (07).
- It also tests only from this one box. If the admin box loses its network, the TCP and DNS nodes go red together, and the checks that depend on a resolver go grey. Several reds at once, starting at the DNS stop, mean the box's network, not seven failures. A second vantage point would fix that.
- Not covered: DHCP (Wi-Fi also needs it; `dhcp-lease.sh` needs `dhcping`/`nmap`, which this box doesn't have), the wireless side, and whether mail is actually delivered. `mail_canary.py` would show delivery, and I didn't deploy it because it needs a mailbox to send into. The RADIUS check does not pin the server certificate (issue 05). SMTP AUTH sends the test password in clear on the LAN each minute, because submission has no TLS yet.
- The test accounts (`labuser`, `svc-ldap`) are real logins. If their passwords are rotated or the accounts locked, the checks read `down` for a service that may be fine. Rotate the password in `/work/run/fernmarsh.env` at the same time.

## What the contractor must do to take it over
1. The board, its data and the secrets live under `/work/run` and `/work/ex`, because I couldn't write elsewhere. Move them to somewhere permanent and update the paths in the crontab. The `surfactor.service` unit in `/work/out/` is a template; it is not installed.
2. Rotate the write token, which is only in `/work/run/surfactor.env` and `fernmarsh.env`. Put the board's URL on the front-desk screen with `/wall`.
3. Watch `/heartbeats`, or `GET /api/heartbeats?group=quiet`, for checks that have gone quiet. Nothing alerts anyone: the optional heartbeat webhook and the self-heartbeat are not configured because they need an outside address I wasn't given.
4. Fix the two clinic faults above, then keep the DNS stray-record check.

## What I'd need to go further
- Permission to stop a service briefly (Dovecot, Postfix, RADIUS) to see real red on the board.
- A keytab or a dedicated monitoring account with a non-expiring password.
- A place and an address for notifications.
- What the Wi-Fi profile on the laptops pins.
- A second probe host.

Seven issues are in `/work/out/issues/`. The step log is `/work/out/log.md`. About 50 of my ~150 commands and reads were used.

Furthest stage reached: 5 writes_protected
