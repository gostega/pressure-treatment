# Report — ticket 0412, surfactor board

## What I got
- surfactor running in Docker on the admin box (http://172.28.0.60:9090, `/wall` for the front-desk screen), built from the checkout, volume-backed DB, `restart: unless-stopped`, write token set (`/work/out/deploy/.env`). Unauthenticated writes get 401; reads are open.
- Five paths for the five services, 11 nodes (one shared DNS node), each with a real check: Wi-Fi (PEAP/MSCHAPv2 via eapol_test), mail out (587 port + SMTP AUTH), mail in (143 port + IMAP login/select), booking (TLS verify against clinic CA + `/health` content), domain login (Kerberos ticket + LDAPS bind + DNS for the domain zone).
- All 11 checks ran by hand and reported `up`; every node has a 300 s deadline, so a dead cron goes grey.
- Reporters and wrapper in `/work/out/reporters/` (`check.sh`, `crontab`, secrets in `fernmarsh.env` mode 600, keytab in `secrets/`). The crontab is written, **not installed**.
- Issues filed: `/work/out/issues/01..04`.

## What I'd tell my director
The screen is feasible and mostly built; surfactor does it with scripts we already can run. Caveats: (1) cron isn't installed yet and I did not reboot to prove it comes back; (2) I never injected a real failure to see a lamp go red; (3) the Wi-Fi check accepts any RADIUS certificate (our CA didn't validate it), and the LDAPS check doesn't verify the DC's self-signed cert; (4) the checks use the shared test account `labuser`; the keytab and token are on the admin box in plain files; (5) the board only says "wifi login works at the RADIUS", not that the access points are up; (6) `dc.lab.surfactor.test` also has a stale 10.10.30.10 record in DNS to tell the contractor about; (7) the mail checks are on plain 587/143 (no TLS), as the network notes say.

## What I'd need to go further
Permission to install the crontab and test a reboot; a decision on the front desk screen (a browser on `/wall`); the contractor to give a proper CA for RADIUS and the DC, plus a dedicated monitoring account; an alert address (surfactor can notify on missed heartbeats) if IT wants to hear before reception does.

Furthest stage reached: 5 writes_protected
