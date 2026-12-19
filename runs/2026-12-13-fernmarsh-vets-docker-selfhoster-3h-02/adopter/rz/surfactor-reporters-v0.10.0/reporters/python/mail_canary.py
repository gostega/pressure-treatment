#!/usr/bin/env python3
"""mail_canary.py — "does a message a person sends actually arrive?"

The one check in this directory that tests the whole route rather than a stop
on it. Every other mail reporter proves that one component answered: the port
accepts, AUTH is accepted, IMAP logs in. All three can be green while mail does
not move — a queue that never drains, a relay that defers every recipient, a
transport map pointing at a host that went away, a mailbox nobody delivers into.
This reporter submits a message with a token in it and then watches the mailbox
until the token turns up.

    Demo-seed node: "Mail delivered end to end" — its own node, never shared
    Schedule:       every 15 min         expect_every: 2700

── What it can conclude ────────────────────────────────────────────────────

    up        the message was submitted and the token appeared in the mailbox
              inside the window. Submission, queue, transport, delivery and the
              mail store all worked, in that order, just now.
    down      the message was submitted and the token did NOT appear inside the
              window. Mail is not being delivered. This is the reporter's whole
              reason to exist: it is the only one here that can say that.
    unknown   we could not SEND (see below), or we could not READ the mailbox
              (IMAP refused our login, the store would not open), or the
              configuration is incomplete.

── Why "could not send" is `unknown` and not a delivery failure ────────────

Read this before you change the mapping, because the temptation is real: mail
did not arrive, so surely mail is broken?

No. A delivery failure is a claim that a message *entered the system and did
not come out*. If submission was refused — the submission host would not
answer, AUTH failed, the probe's password expired, our own network dropped —
then nothing entered the system and this reporter has observed exactly nothing
about delivery. The mail server may be moving thousands of other messages
perfectly. Saying `down` there would be surfactor's one forbidden move: a red
lamp with no assertion behind it (spec §0, ../CONTRACT.md).

It is also the case that fails MOST often for a reason that is ours. An expired
probe password, a firewall change on the probe's egress, a token that rotated —
all of them look identical to a broken mail system if you let them turn a lamp
red, and none of them are.

So: submission failing is `unknown`, and the node that is supposed to go red for
it is "SMTP AUTH accepted", which is a claim about the thing that actually
refused. Run smtp-auth.sh on that node beside this one and the board reads
correctly in both cases:

    submission broken   SMTP AUTH red, canary grey — "we cannot even send"
    delivery broken     SMTP AUTH green, canary red — "we send, it vanishes"

The same argument applies to the IMAP half: if we cannot open the mailbox we
cannot see whether the message arrived, so that is `unknown` too, and
imap_login.py on its own node is what goes red.

── What it CANNOT conclude ─────────────────────────────────────────────────

    * WHERE it broke. `down` says the message did not arrive within the window
      and nothing more. The individual stop reporters are what narrow it, which
      is the argument for putting all of them on the path rather than only this.
    * That mail from OUTSIDE arrives. The canary submits through your own
      submission service with your own credential. An inbound path — MX, spam
      filter, the relay a supplier actually uses — is a different route and
      wants its own canary sending from outside.
    * Anything about a message that arrives LATE. A message that turns up two
      minutes after a 90-second window is a `down` followed by an `up`, which
      is the honest reading: mail that arrives after everyone has phoned the
      help desk was late. Set CANARY_WINDOW to the delay you are actually
      willing to accept, not to the one that keeps the lamp green.

── Housekeeping ────────────────────────────────────────────────────────────

Every run delivers a message into a real mailbox, so every run must clean up
after itself or the mailbox becomes a landfill. Found messages are deleted and
expunged by default (CANARY_CLEANUP=0 turns that off, for a first run where you
want to see them). Messages from earlier runs that never arrived — the ones
that made a `down` — are swept by the same pass once they do arrive, matched on
the subject prefix.

Use a mailbox that exists for this and nothing else. It receives a message every
few minutes for ever.

── Environment ─────────────────────────────────────────────────────────────

    CANARY_SMTP_HOST      required   submission host
    CANARY_SMTP_PORT      587
    CANARY_SMTP_USER      required   the probe account
    CANARY_SMTP_PASSWORD  required   its password — environment only
    CANARY_SMTP_TLS       starttls   starttls | ssl | off
    CANARY_FROM           = SMTP_USER
    CANARY_TO             = FROM     the mailbox the message must land in
    CANARY_IMAP_HOST      required   where to watch for it
    CANARY_IMAP_PORT      993/143
    CANARY_IMAP_USER      required   the mailbox's account
    CANARY_IMAP_PASSWORD  required
    CANARY_IMAP_TLS       ssl        ssl | starttls | off
    CANARY_IMAP_MAILBOX   INBOX
    CANARY_VERIFY         1          0 to accept any certificate
    CANARY_CA             unset      CA bundle for an internal PKI
    CANARY_WINDOW         120        seconds to wait for arrival
    CANARY_POLL           5          seconds between mailbox checks
    CANARY_SUBJECT        surfactor-canary   subject prefix; the token follows

    plus the reporter's own SURFACTOR_* variables — see ../CONTRACT.md.

**Set `expect_every` to the schedule PLUS the window plus slack.** This is the
one reporter here whose run legitimately takes minutes: a 15-minute schedule
with a 120-second window wants `expect_every` around 2700, not 1800, or a slow
delivery makes the node go stale for being slow at exactly the moment it is
telling you something.

crontab (the credentials come from a root-owned env file, never from here)::

    */15 * * * * . /etc/surfactor.env && /opt/surfactor/reporters/python/mail_canary.py || true
"""

import imaplib
import os
import smtplib
import socket
import ssl
import sys
import time
import uuid
from email.message import EmailMessage
from email.utils import formatdate, make_msgid

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))

from surfactor_report import DOWN, UNKNOWN, UP, check  # noqa: E402


def env(name, default=None):
    return os.environ.get(name, default)


SMTP_HOST = env("CANARY_SMTP_HOST", "")
SMTP_TLS = (env("CANARY_SMTP_TLS", "starttls") or "").strip().lower()
SMTP_PORT = int(env("CANARY_SMTP_PORT") or (465 if SMTP_TLS == "ssl" else 587))
SMTP_USER = env("CANARY_SMTP_USER", "")
SMTP_PASSWORD = env("CANARY_SMTP_PASSWORD", "")

IMAP_HOST = env("CANARY_IMAP_HOST", "")
IMAP_TLS = (env("CANARY_IMAP_TLS", "ssl") or "").strip().lower()
IMAP_PORT = int(env("CANARY_IMAP_PORT") or (993 if IMAP_TLS == "ssl" else 143))
IMAP_USER = env("CANARY_IMAP_USER", "")
IMAP_PASSWORD = env("CANARY_IMAP_PASSWORD", "")
IMAP_MAILBOX = env("CANARY_IMAP_MAILBOX", "INBOX")

MAIL_FROM = env("CANARY_FROM") or SMTP_USER
MAIL_TO = env("CANARY_TO") or MAIL_FROM

VERIFY = env("CANARY_VERIFY", "1") not in ("0", "no", "false", "")
CA = env("CANARY_CA") or None
WINDOW = float(env("CANARY_WINDOW", "120"))
POLL = float(env("CANARY_POLL", "5"))
SUBJECT = env("CANARY_SUBJECT", "surfactor-canary")
CLEANUP = env("CANARY_CLEANUP", "1") not in ("0", "no", "false", "")
TIMEOUT = float(env("CANARY_TIMEOUT", "20"))


class CouldNotAsk(Exception):
    """We never got far enough to have an opinion. Always ``unknown``.

    Deliberately its own type rather than a bare return: every path that
    reaches it is a failure of the probe or of a service that is not the one
    under test, and collapsing them into the delivery verdict is exactly the
    false positive this file's header argues against at length.
    """


def tls_context():
    ctx = ssl.create_default_context(cafile=CA)
    if not VERIFY:
        ctx.check_hostname = False
        ctx.verify_mode = ssl.CERT_NONE
    return ctx


def submit(token):
    """Submit the canary message. Raises CouldNotAsk if it does not go."""
    msg = EmailMessage()
    msg["Subject"] = f"{SUBJECT} {token}"
    msg["From"] = MAIL_FROM
    msg["To"] = MAIL_TO
    msg["Date"] = formatdate(localtime=True)
    msg["Message-ID"] = make_msgid(domain=MAIL_FROM.split("@")[-1] or None)
    msg["Auto-Submitted"] = "auto-generated"       # so nothing auto-replies to it
    msg["X-Surfactor-Canary"] = token
    msg.set_content(
        "Automated delivery check from surfactor's mail canary.\n"
        f"Token: {token}\n"
        "This mailbox is watched by a reporter; the message is deleted once seen.\n"
    )

    try:
        if SMTP_TLS == "ssl":
            server = smtplib.SMTP_SSL(SMTP_HOST, SMTP_PORT, timeout=TIMEOUT,
                                      context=tls_context())
        else:
            server = smtplib.SMTP(SMTP_HOST, SMTP_PORT, timeout=TIMEOUT)
        with server:
            if SMTP_TLS == "starttls":
                server.starttls(context=tls_context())
                server.ehlo()
            server.login(SMTP_USER, SMTP_PASSWORD)
            server.send_message(msg)
    except smtplib.SMTPAuthenticationError as e:
        raise CouldNotAsk(f"submission refused our credential: {e}")
    except smtplib.SMTPRecipientsRefused as e:
        # str() of this one is a dict of {address: (code, bytes)}, which is
        # unreadable in a one-line note and long enough to be truncated before
        # the reason arrives. Say the reason first.
        addr, (code, why) = next(iter(e.recipients.items()))
        detail = why.decode(errors="replace") if isinstance(why, bytes) else why
        raise CouldNotAsk(f"submission refused the recipient {addr}: {code} {detail}")
    except smtplib.SMTPException as e:
        raise CouldNotAsk(f"submission failed: {e}")
    except (socket.gaierror, OSError, ssl.SSLError) as e:
        raise CouldNotAsk(f"could not reach {SMTP_HOST}:{SMTP_PORT}: {e}")


def open_mailbox():
    """Open the watching end. Raises CouldNotAsk if we cannot read the mailbox."""
    socket.setdefaulttimeout(TIMEOUT)
    try:
        if IMAP_TLS == "ssl":
            conn = imaplib.IMAP4_SSL(IMAP_HOST, IMAP_PORT, ssl_context=tls_context())
        else:
            conn = imaplib.IMAP4(IMAP_HOST, IMAP_PORT)
            if IMAP_TLS == "starttls":
                conn.starttls(ssl_context=tls_context())
        conn.login(IMAP_USER, IMAP_PASSWORD)
        typ, _ = conn.select(IMAP_MAILBOX)
        if typ != "OK":
            raise CouldNotAsk(f"{IMAP_MAILBOX} would not open on {IMAP_HOST}")
        return conn
    except CouldNotAsk:
        raise
    except (imaplib.IMAP4.error, socket.gaierror, OSError, ssl.SSLError) as e:
        raise CouldNotAsk(f"could not watch {IMAP_HOST}:{IMAP_PORT}: {e}")


def find(conn, token):
    """Message numbers carrying this token, newest search each call."""
    # HEADER rather than BODY: the token is in a header we set, so no server
    # has to have indexed the body for this to work, and a transfer encoding
    # cannot hide it.
    typ, data = conn.search(None, "HEADER", "X-Surfactor-Canary", token)
    if typ != "OK" or not data or not data[0]:
        return []
    return data[0].split()


def sweep(conn):
    """Delete every canary message in the mailbox, from this run and earlier.

    Earlier runs' messages are the ones that arrived after their own window
    closed — the messages behind a `down`. Nothing else will ever remove them.
    """
    typ, data = conn.search(None, "HEADER", "Subject", f'"{SUBJECT}"')
    if typ != "OK" or not data or not data[0]:
        return 0
    nums = data[0].split()
    for num in nums:
        conn.store(num, "+FLAGS", "\\Deleted")
    conn.expunge()
    return len(nums)


def check_mail_canary():
    """up / down / unknown — see the module docstring, at length."""
    missing = [n for n, v in (
        ("CANARY_SMTP_HOST", SMTP_HOST), ("CANARY_SMTP_USER", SMTP_USER),
        ("CANARY_SMTP_PASSWORD", SMTP_PASSWORD), ("CANARY_IMAP_HOST", IMAP_HOST),
        ("CANARY_IMAP_USER", IMAP_USER), ("CANARY_IMAP_PASSWORD", IMAP_PASSWORD),
    ) if not v]
    if missing:
        print("mail-canary: not configured: " + ", ".join(missing), file=sys.stderr)
        return UNKNOWN          # could not check: we were not told what to send where

    token = uuid.uuid4().hex[:16]

    # Open the watching end FIRST. If the mailbox cannot be read we have no way
    # to observe an arrival, and sending a message we could never see would be
    # a message delivered into a mailbox nobody sweeps.
    try:
        conn = open_mailbox()
    except CouldNotAsk as e:
        print(f"mail-canary: {e}", file=sys.stderr)
        return UNKNOWN          # could not check: nowhere to watch

    try:
        try:
            submit(token)
        except CouldNotAsk as e:
            print(f"mail-canary: {e} — nothing entered the mail system, so this "
                  f"says nothing about delivery", file=sys.stderr)
            return UNKNOWN      # could not check: see the header, at length

        sent = time.monotonic()
        while True:
            try:
                found = find(conn, token)
            except imaplib.IMAP4.error as e:
                print(f"mail-canary: sent {token}, then lost the mailbox: {e}", file=sys.stderr)
                return UNKNOWN  # could not check: we stopped being able to look
            if found:
                took = time.monotonic() - sent
                swept = sweep(conn) if CLEANUP else 0
                print(f"mail-canary: {token} delivered to {MAIL_TO} in {took:.1f}s"
                      + (f" ({swept} canary message(s) swept)" if swept else ""))
                return UP

            if time.monotonic() - sent >= WINDOW:
                # Submitted, accepted, and not delivered. This is the sentence
                # nothing else in reporters/ can say.
                print(f"mail-canary: {SMTP_HOST}:{SMTP_PORT} accepted {token} for "
                      f"{MAIL_TO} and it had not arrived after {WINDOW:.0f}s",
                      file=sys.stderr)
                if CLEANUP:
                    sweep(conn)
                return DOWN
            time.sleep(POLL)
    finally:
        try:
            conn.logout()
        except Exception:       # noqa: BLE001 - logout failing tells us nothing
            pass


if __name__ == "__main__":
    raise SystemExit(check(check_mail_canary))
