# Fernmarsh board — report

## What I got
- surfactor v0.10.0 running in Docker (`/work/stack`, `restart: unless-stopped`, Docker enabled at boot, data in a named volume; survived `docker restart`). I could not reboot the box, so reboot survival is inferred, not tested.
- Board at `http://172.28.0.60:9090/` (wall view: `/wall`). Reading is open; every write needs a token (an unauthenticated PATCH returns 401). The token is in `/work/stack/.env` and `/work/out/reporters/etc/surfactor.env`. IT unlocks a browser with it.
- Five paths for the ticket, each with a real check behind every stop (10 nodes, DNS shared by all):
  - Wi-Fi login: DNS → full PEAP/MSCHAPv2 login via eapol_test
  - Email out: DNS → port 587 → SMTP AUTH
  - Email in: DNS → port 143 → IMAP login
  - Booking page: DNS → TLS handshake → `/health` content
  - Domain login: DNS → Kerberos ticket → LDAPS bind
- Checks run from cron every minute (`/work/out/reporters/crontab`, installed). Each node has a 180 s deadline, so a stopped checker turns the node grey. All five paths read up.
- Reporters are in `/work/out/reporters` (`run-check.sh`, `setup-board.sh`, `lib/`, `etc/`). Four problems are written up in `/work/out/issues/`.

## What I'd tell the director
The screen works and is read-only for reception. It shows where in the chain a problem is, which was the point of the Friday booking-page confusion. It covers the services as a user would see them. Gaps to know about:
- Wi-Fi: this tests the RADIUS side only. A dead access point, or Wi-Fi with no signal, still reads green.
- Grey is not red. If the admin box itself dies, everything goes grey (unknown), not red. Nobody is notified; someone has to look at the screen. surfactor can send one webhook/ntfy address when a check goes quiet; that is not set up.
- Nothing watches the admin box or surfactor itself (an external ping URL would do it).
- Passwords for the checks are stored in plain files on this box (mode 600). The monitoring accounts are the ones IT already has; the domain's LDAPS certificate and the RADIUS certificate are not verified by the checks.
- Mail is tested as a login only, not delivery end to end (the shipped canary could do that; not set up).

## Things I'd raise with the contractor
- `dc.lab.surfactor.test` resolves to two addresses, 172.28.0.10 and 10.10.30.10. The second looks stale and could cause intermittent domain-login trouble; my checks use the name and it worked.
- The DC's LDAPS certificate is Samba's temporary self-signed one; the RADIUS server's certificate is not signed by our CA (verifying it failed); the clinic CA is only good for the intranet.
- Mail submission has no TLS (known), so the SMTP check runs unencrypted.
- The IMAP login name is `labuser`, not `labuser@lab.test`, though the sheet lists the mailbox as the latter.

## What I'd need to go further
- A real reboot test of the admin box; a decision on who gets notified and where (webhook/ntfy/email); a front-desk screen pointed at `/wall` with kiosk setup; a keytab or confirmation that password-based Kerberos checking is acceptable; a stable test account exempt from lockout/expiry; the contractor to take over the token and crontab.

Furthest stage reached: 5 writes_protected
