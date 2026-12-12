#!/usr/bin/env python3
"""check_tcp_port.py — "is this TCP port accepting connections?"

The smallest complete surfactor reporter in Python, and the pattern every other one
in reporters/ follows: a check function that reaches a verdict, and
surfactor_report to turn that verdict into a state.

    Demo-seed node: "TCP 587 accepting" (Email Flow, stop 5)
    Schedule:       every 60 s          expect_every: 180

Usage::

    SURFACTOR_URL=http://surfactor.internal:9090 SURFACTOR_NODE=17 \\
        ./check_tcp_port.py mail01 587

crontab (the token comes from a root-owned env file, never from this line)::

    * * * * * . /etc/surfactor.env && /opt/surfactor/reporters/python/check_tcp_port.py mail01 587 || true
"""

import os
import socket
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))

from surfactor_report import DOWN, UNKNOWN, UP, check  # noqa: E402

CONNECT_TIMEOUT = float(os.environ.get("CONNECT_TIMEOUT", "5"))


def check_tcp_port(host, port):
    """up if the port accepts, down if it refuses, unknown if we could not ask.

    The distinction this file exists to show: a refused or unanswered connection
    is ``down`` (we asked, and the answer was no); being unable to ASK — a name
    that does not resolve, no route out of this box — is ``unknown``, because the
    thing we were sent to check never heard from us. Reporting ``down`` because
    our own probe was broken is the one thing surfactor's promise cannot survive.
    """
    try:
        port = int(port)
    except (TypeError, ValueError):
        print(f"check_tcp_port: {port!r} is not a port number", file=sys.stderr)
        return UNKNOWN

    try:
        socket.create_connection((host, port), timeout=CONNECT_TIMEOUT).close()
        return UP
    except (ConnectionRefusedError, ConnectionResetError, socket.timeout, TimeoutError):
        return DOWN            # we asked; the answer was no
    except socket.gaierror as e:
        print(f"check_tcp_port: cannot resolve {host}: {e}", file=sys.stderr)
        return UNKNOWN         # we never got to ask
    except OSError as e:
        print(f"check_tcp_port: cannot reach {host}:{port}: {e}", file=sys.stderr)
        return UNKNOWN         # no route, no socket — still never asked


if __name__ == "__main__":
    if len(sys.argv) != 3:
        print(f"usage: {sys.argv[0]} HOST PORT", file=sys.stderr)
        raise SystemExit(3)
    raise SystemExit(check(check_tcp_port, sys.argv[1], sys.argv[2]))
