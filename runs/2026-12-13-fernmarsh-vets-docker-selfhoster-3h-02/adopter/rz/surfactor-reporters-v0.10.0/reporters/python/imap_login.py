#!/usr/bin/env python3
"""imap_login.py — "can a mail client actually log in and open its inbox?"

Not "is TCP 143 open", and not "does it print a greeting". An IMAP server whose
authentication back end has gone — the passdb unreadable, the LDAP it consults
unreachable, the password file owned by the wrong user — listens perfectly,
greets perfectly, and refuses every login. Nobody can read their mail, and a
port check calls it healthy. This reporter does a real LOGIN with a real
account and then SELECTs a mailbox.

    Demo-seed node: "Roundcube → Dovecot IMAP auth" (Webmail UI, stop 5)
    Schedule:       every 5 min          expect_every: 900

Why Python and not openssl s_client, when the rest of this directory reaches
for shell first: ``imaplib`` speaks all three transports (implicit TLS,
STARTTLS, plaintext) through one interface and reads *tagged* responses, so a
``NO`` is genuinely a ``NO``. Driving IMAP through ``openssl s_client`` means
piping commands blind and grepping a transcript, and the difference between "the
server said no" and "we could not read what it said" is the entire distinction
this reporter exists to make. Standard library only — nothing to pip install on
a jump box.

── What it can conclude ────────────────────────────────────────────────────

    up        LOGIN succeeded and the mailbox opened. The whole authentication
              chain behind IMAP is working, and there is a mailbox on the other
              side of it.
    degraded  LOGIN succeeded and SELECT did not. Authentication is healthy;
              the mail store is not — an unmounted maildir, a permissions
              change, a mailbox someone deleted. The service works and is going
              wrong, which is what amber is for.
    down      the server answered and REFUSED the login (a tagged ``NO``).
              See the account note below: this is the one outcome that depends
              on the probe's own account staying sound.
    unknown   nothing answered, the name will not resolve, TLS would not
              negotiate, the greeting was ``* BYE``, or the server answered
              ``BAD`` (a protocol error is our fault, not its health).

── Why a refused CONNECTION is `unknown` here ──────────────────────────────

Same boundary as smtp-auth.sh, for the same reason. This node's question is
"does authentication work", and a connection that never produced a greeting
exercised none of it. Give "TCP 143 accepting" its own node and a dead IMAP
host reads red there and grey here — one outage, two honest answers, and the
red one names the stop that actually failed.

── The test account is part of the check ───────────────────────────────────

``down`` means "the server refused THIS account", which is news about the
service only while the account is sound. Give the probe a dedicated mailbox
used by nothing else, exempt from password expiry and from lockout, and rotate
its password on a calendar rather than during an outage.

── Environment ─────────────────────────────────────────────────────────────

    IMAP_HOST       required   the IMAP host
    IMAP_PORT       993/143    993 when IMAP_TLS=ssl, 143 otherwise
    IMAP_USER       required   the probe account
    IMAP_PASSWORD   required   its password — environment only, never argv
    IMAP_TLS        ssl        ssl | starttls | off
                               `off` puts the password on the wire in the
                               clear and is for a lab and nothing else
    IMAP_VERIFY     1          0 to accept any certificate (say why in the
                               node's description if you do)
    IMAP_CA         unset      CA bundle, for an internal PKI
    IMAP_MAILBOX    INBOX      the mailbox to SELECT
    IMAP_TIMEOUT    15         seconds for the whole exchange

    plus the reporter's own SURFACTOR_* variables — see ../CONTRACT.md.

crontab (the credentials come from a root-owned env file, never from here)::

    */5 * * * * . /etc/surfactor.env && /opt/surfactor/reporters/python/imap_login.py || true
"""

import imaplib
import os
import socket
import ssl
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))

from surfactor_report import DEGRADED, DOWN, UNKNOWN, UP, check  # noqa: E402

TLS = os.environ.get("IMAP_TLS", "ssl").strip().lower()
HOST = os.environ.get("IMAP_HOST", "")
PORT = int(os.environ.get("IMAP_PORT") or (993 if TLS == "ssl" else 143))
USER = os.environ.get("IMAP_USER", "")
PASSWORD = os.environ.get("IMAP_PASSWORD", "")
VERIFY = os.environ.get("IMAP_VERIFY", "1") not in ("0", "no", "false", "")
CA = os.environ.get("IMAP_CA") or None
MAILBOX = os.environ.get("IMAP_MAILBOX", "INBOX")
TIMEOUT = float(os.environ.get("IMAP_TIMEOUT", "15"))


def tls_context():
    """A context that verifies by default and says so when it is told not to."""
    ctx = ssl.create_default_context(cafile=CA)
    if not VERIFY:
        ctx.check_hostname = False
        ctx.verify_mode = ssl.CERT_NONE
    return ctx


def connect():
    """Open the connection the transport asks for.

    The timeout is set with ``socket.setdefaulttimeout`` rather than imaplib's
    own ``timeout=`` keyword, which only arrived in Python 3.9 — and the whole
    point of this directory is that it runs on the jump box nobody upgrades.
    A reporter that hangs for ever is worse than one that reports ``unknown``.

    Anything raised here is a failure to ASK, and the caller turns it into
    ``unknown``. Nothing in this function can produce a verdict about the
    service's health, which is exactly why it is separate from the login.
    """
    socket.setdefaulttimeout(TIMEOUT)
    if TLS == "ssl":
        return imaplib.IMAP4_SSL(HOST, PORT, ssl_context=tls_context())
    conn = imaplib.IMAP4(HOST, PORT)
    if TLS == "starttls":
        conn.starttls(ssl_context=tls_context())
    return conn


def check_imap_login():
    """up / degraded / down / unknown — see the module docstring."""
    if not HOST or not USER or not PASSWORD:
        print("imap-login: IMAP_HOST, IMAP_USER and IMAP_PASSWORD must be set", file=sys.stderr)
        return UNKNOWN          # could not check: we were not told who to be
    if TLS not in ("ssl", "starttls", "off"):
        print(f"imap-login: IMAP_TLS must be ssl|starttls|off, not {TLS!r}", file=sys.stderr)
        return UNKNOWN          # could not check: our own configuration

    try:
        conn = connect()
    except socket.gaierror as e:
        print(f"imap-login: cannot resolve {HOST}: {e}", file=sys.stderr)
        return UNKNOWN          # could not check: we never found the server
    except ssl.SSLError as e:
        print(f"imap-login: TLS would not negotiate with {HOST}:{PORT}: {e}", file=sys.stderr)
        return UNKNOWN          # could not check: no session to authenticate in
    except imaplib.IMAP4.error as e:
        # imaplib raises this when the greeting is `* BYE` — the server is
        # alive and declining to talk (too many connections, shutting down).
        # It is not a refusal of our credential, so it is not a `down`.
        print(f"imap-login: {HOST}:{PORT} greeted us and hung up: {e}", file=sys.stderr)
        return UNKNOWN          # could not check: it would not hold a session
    except (OSError, socket.timeout, TimeoutError) as e:
        print(f"imap-login: no IMAP greeting from {HOST}:{PORT}: {e}", file=sys.stderr)
        return UNKNOWN          # could not check: the TCP node's question, not ours

    try:
        try:
            conn.login(USER, PASSWORD)
        except imaplib.IMAP4.error as e:
            # imaplib raises IMAP4.error for a tagged NO and IMAP4.abort for a
            # connection that died mid-command. `abort` is a subclass, so it is
            # caught first, below — what reaches here really is the server
            # saying no.
            if isinstance(e, imaplib.IMAP4.abort):
                raise
            print(f"imap-login: LOGIN REFUSED for {USER} by {HOST}:{PORT}: {e}", file=sys.stderr)
            return DOWN         # down: it ran the authentication and said no

        typ, data = conn.select(MAILBOX, readonly=True)
        if typ != "OK":
            detail = data[0].decode(errors="replace") if data and data[0] else typ
            print(f"imap-login: logged in as {USER} but {MAILBOX} would not open: {detail}",
                  file=sys.stderr)
            return DEGRADED     # degraded: authentication works, the store does not

        count = data[0].decode(errors="replace") if data and data[0] else "?"
        print(f"imap-login: {USER} logged in to {HOST}:{PORT}; {MAILBOX} holds {count} message(s)")
        return UP
    except imaplib.IMAP4.abort as e:
        print(f"imap-login: the connection died mid-command: {e}", file=sys.stderr)
        return UNKNOWN          # could not check: no verdict was reached
    finally:
        try:
            conn.logout()
        except Exception:       # noqa: BLE001 - logout failing tells us nothing
            pass


if __name__ == "__main__":
    raise SystemExit(check(check_imap_login))
