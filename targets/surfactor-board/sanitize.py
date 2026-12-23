"""Blank everything on a copied surfactor board that could reach outside the
host, before the instance starts on it (ADR 0010).

    python3 -I sanitize.py <copied surfactor.db>

surfactor keeps its outward addresses as rows of the `settings` table
(pkg/store/settings.go): the status-page relay (status_webhook_url), the
heartbeat alert (alert_webhook_url), its own heartbeat out
(self_heartbeat_url), the inbound maintenance feed (status_inbound_url) and
the suite links (suite_*). Every `*_url` and `suite_*` value, and any other
value that holds a URL whatever its name (issue #12), is blanked and the
automatic switches turned off; then the table is read back and the
script fails if any outward value is left, so the instance never starts on
a board that could call out. From v0.15.0 alerts go to rows of a `channels`
table, each holding its address or bot token as `secret`; those rows are
deleted, since a Slack token names no URL to look for. Run only on the
operator's copy.
"""

import re
import sqlite3
import sys

OFF = {"self_heartbeat_on": "false", "status_webhook_auto": "false"}


URL = re.compile(r"[a-z][a-z0-9+.-]*://", re.I)


def outward(key, value=""):
    return key.endswith("_url") or key.startswith("suite_") or bool(URL.search(value or ""))


def drop_channels(db):
    """Delete every alert channel and what it was told; returns their names."""
    has = lambda t: db.execute("SELECT 1 FROM sqlite_master WHERE type='table' AND name=?", (t,)).fetchone()
    if not has("channels"):
        return []
    names = [f"channel {n}" for (n,) in db.execute("SELECT name FROM channels")]
    if has("alert_states"):
        db.execute("DELETE FROM alert_states")
    db.execute("DELETE FROM channels")
    db.commit()
    return names


def sanitize(path):
    db = sqlite3.connect(path)
    try:
        dropped = drop_channels(db)
        if not db.execute("SELECT 1 FROM sqlite_master WHERE type='table' AND name='settings'").fetchone():
            return dropped
        rows = db.execute("SELECT key, value FROM settings").fetchall()
        changed = []
        for key, value in rows:
            new = "" if outward(key, value) else OFF.get(key, value)
            if new != value:
                db.execute("UPDATE settings SET value = ? WHERE key = ?", (new, key))
                changed.append(key)
        db.commit()
        left = [k for k, v in db.execute("SELECT key, value FROM settings") if outward(k, v) and v]
        if left:
            raise SystemExit(f"sanitize: still set after blanking: {', '.join(left)}")
        return dropped + changed
    finally:
        db.close()


def main():
    if len(sys.argv) != 2:
        print(__doc__, file=sys.stderr)
        return 2
    changed = sanitize(sys.argv[1])
    print("blanked: " + (", ".join(sorted(changed)) or "nothing was set"))
    return 0


if __name__ == "__main__":
    sys.exit(main())
