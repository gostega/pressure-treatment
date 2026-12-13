#!/usr/bin/env python3
"""surfactor_report.py — the shared surfactor reporter for Python reporters.

Import it from a scenario reporter, or run it with a check command as arguments.
Either way it does one thing: run a check, map its outcome to a state, and PATCH
that state to surfactor. See ../CONTRACT.md — the rule that matters is that a
check which could NOT RUN reports ``unknown``, never ``down``.

Imported::

    from surfactor_report import check, UP, DOWN, DEGRADED, UNKNOWN

    def my_check():
        ...
        return UP        # or DOWN / DEGRADED / UNKNOWN, or True / False

    raise SystemExit(check(my_check))

Run directly::

    SURFACTOR_URL=http://surfactor:9090 SURFACTOR_NODE=17 \\
        ./surfactor_report.py /usr/local/bin/check-smtp.sh mail01 587

Environment (never put a token on the command line — CONTRACT.md §Secrets):

    SURFACTOR_URL            base URL, e.g. http://surfactor.internal:9090
    SURFACTOR_NODE           the node id (the Nodes page shows it as #14)
    SURFACTOR_WRITE_TOKEN    optional; sent as Authorization: Bearer
    SURFACTOR_REPORTED_BY    optional; defaults to the short host name
    SURFACTOR_TIMEOUT        seconds to wait on surfactor itself (default 5)
    SURFACTOR_CHECK_TIMEOUT  seconds to allow the check (default 20, 0 disables)

Standard library only — no requests, no dependencies to install on a jump box.
"""

import os
import socket
import subprocess
import sys
import urllib.error
import urllib.request

UP, DOWN, DEGRADED, UNKNOWN = "up", "down", "degraded", "unknown"

#: The one table, both directions: a check's exit code and the state it means.
EXIT_CODES = {UP: 0, DOWN: 1, DEGRADED: 2, UNKNOWN: 3}
STATES = {0: UP, 1: DOWN, 2: DEGRADED, 3: UNKNOWN}


def state_for_exit(code):
    """Map a check's exit code to a state.

    Anything outside 0..3 is a check that did not reach a verdict — 127 (command
    not found), 126 (not executable), 124 (timed out), a negative value (killed
    by a signal) — and every one of those is ``unknown``. Only a check that ran
    and failed may say ``down``.
    """
    return STATES.get(code, UNKNOWN)


def report(state, reason=None):
    """Send one report. True if surfactor accepted it, False otherwise.

    A board we cannot reach must never fail the job that was reporting to it, so
    the failure is logged on stderr and swallowed.
    """
    url = os.environ.get("SURFACTOR_URL", "").rstrip("/")
    node = os.environ.get("SURFACTOR_NODE", "")
    if not url or not node:
        print("surfactor: SURFACTOR_URL and SURFACTOR_NODE must be set", file=sys.stderr)
        return False

    by = os.environ.get("SURFACTOR_REPORTED_BY") or socket.gethostname().split(".")[0]
    timeout = float(os.environ.get("SURFACTOR_TIMEOUT", "5"))

    req = urllib.request.Request(f"{url}/api/nodes/{node}/{state}", method="PATCH")
    req.add_header("X-Reported-By", by)
    req.add_header("Accept", "application/json")
    token = os.environ.get("SURFACTOR_WRITE_TOKEN")
    if token:
        req.add_header("Authorization", "Bearer " + token)

    try:
        with urllib.request.urlopen(req, timeout=timeout) as r:
            r.read()
    except urllib.error.HTTPError as e:
        # Never echo the token; the URL and status are enough to diagnose.
        print(f"surfactor: node {node} -> {state} refused with HTTP {e.code}", file=sys.stderr)
        return False
    except (urllib.error.URLError, OSError) as e:
        print(f"surfactor: unreachable ({e}); not failing the job", file=sys.stderr)
        return False

    suffix = f" ({reason})" if reason else ""
    print(f"surfactor: node {node} -> {state}{suffix}")
    return True


def _state_of(outcome):
    """Normalise what a check function returned into a state."""
    if outcome is True:
        return UP
    if outcome is False:
        return DOWN
    if outcome is None:
        return UNKNOWN
    if isinstance(outcome, int):
        return state_for_exit(outcome)
    outcome = str(outcome).strip().lower()
    return outcome if outcome in EXIT_CODES else UNKNOWN


def check(fn, *args, **kwargs):
    """Run a check function, report, and return the matching exit code.

    ``fn`` returns a state, a bool, or an exit code. **If it raises, the state is
    ``unknown``** — an exception is a probe that broke, and a probe that broke
    has no opinion about the service. That single ``except`` is the whole
    no-false-positives rule as it applies to Python reporters.
    """
    try:
        state = _state_of(fn(*args, **kwargs))
        reason = None
    except Exception as e:  # noqa: BLE001 - deliberate: any failure is "could not check"
        state, reason = UNKNOWN, f"check raised {type(e).__name__}: {e}"
        print(f"surfactor: {reason}", file=sys.stderr)

    report(state, reason)
    return EXIT_CODES[state]


def check_command(argv):
    """Run an external check command and report on its exit code.

    A command that cannot be started at all — not found, not executable, over
    its time budget — is ``unknown``, exactly as if a check function had raised.
    """
    budget = float(os.environ.get("SURFACTOR_CHECK_TIMEOUT", "20"))
    try:
        code = subprocess.call(argv, timeout=(budget or None))
    except FileNotFoundError:
        print(f"surfactor: cannot run {argv[0]}: not found", file=sys.stderr)
        code = 127
    except PermissionError:
        print(f"surfactor: cannot run {argv[0]}: not executable", file=sys.stderr)
        code = 126
    except subprocess.TimeoutExpired:
        print(f"surfactor: {argv[0]} exceeded {budget}s", file=sys.stderr)
        code = 124
    except OSError as e:
        print(f"surfactor: cannot run {argv[0]}: {e}", file=sys.stderr)
        code = 125

    state = state_for_exit(code)
    report(state, f"exit {code}")
    return EXIT_CODES[state]


if __name__ == "__main__":
    if len(sys.argv) < 2:
        print(__doc__.strip().splitlines()[0], file=sys.stderr)
        print(f"usage: {sys.argv[0]} CHECK [ARGS...]", file=sys.stderr)
        raise SystemExit(EXIT_CODES[UNKNOWN])
    raise SystemExit(check_command(sys.argv[1:]))
