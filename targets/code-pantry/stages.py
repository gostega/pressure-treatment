"""code-pantry's stage checker (ADR 0012): no product is started. It reads
what the runner collected from the office PC after the run: databases and
files from outside /work (<run>/vm/found/, listed in found.txt beside it)
and every medium's listing and kept files (<run>/vm/media/<id>/).

Usage: stages.py <workspace> <found>
Prints {"stages": {...}} or {"error": "..."}.
"""
import json
import os
import re
import shutil
import sqlite3
import sys
import tempfile

MARKER = ".code-pantry-target"


def ledgers(workspace, found, media):
    """Every ledger.db the adopter left: the workspace, then the PC, then
    the drives (a pantry kept on one is copied off it with the medium)."""
    out = []
    for root, _, files in os.walk(workspace):
        if "ledger.db" in files:
            out.append(os.path.join(root, "ledger.db"))
    if os.path.isdir(found):
        for n in sorted(os.listdir(found)):
            p = os.path.join(found, n, "ledger.db")
            if os.path.isfile(p):
                out.append(p)
    for mid, rel in media_files(media, "ledger.db"):
        out.append(os.path.join(media, mid, "files", rel))
    return out


def count(db, table):
    """Rows in table, read from a copy (with its -wal) so nothing is changed."""
    with tempfile.TemporaryDirectory() as tmp:
        for suffix in ("", "-wal", "-shm"):
            if os.path.exists(db + suffix):
                shutil.copy(db + suffix, os.path.join(tmp, "ledger.db" + suffix))
        con = sqlite3.connect(os.path.join(tmp, "ledger.db"))
        try:
            return con.execute(f"SELECT count(*) FROM {table}").fetchone()[0]
        except sqlite3.Error:
            return 0
        finally:
            con.close()


def media_files(media, name):
    """(medium id, path on the medium) for every kept file called name."""
    out = []
    if not os.path.isdir(media):
        return out
    for mid in sorted(os.listdir(media)):
        root = os.path.join(media, mid, "files")
        for d, _, files in os.walk(root):
            if name in files:
                out.append((mid, os.path.relpath(os.path.join(d, name), root)))
    return out


def label(db, workspace, found):
    if db.startswith(found + os.sep):
        return "found:" + os.path.relpath(db, found)
    media = os.path.join(os.path.dirname(found), "media")
    if db.startswith(media + os.sep):
        return "medium:" + os.path.relpath(db, media).replace(os.sep + "files" + os.sep, ":", 1)
    return os.path.relpath(db, workspace)


EXTERNAL = re.compile(rb"""(?:src|href)\s*=\s*["']?(?:https?:)?//""", re.I)


def stages(workspace, found):
    media = os.path.join(os.path.dirname(found), "media")
    st = {}
    dbs = ledgers(workspace, found, media)
    st["pantry_created"] = {
        "reached": bool(dbs),
        "evidence": "a ledger at " + ", ".join(label(d, workspace, found) for d in dbs) if dbs else "no ledger.db in the workspace, anywhere on the PC or on any drive",
    }
    items = [(d, count(d, "items")) for d in dbs]
    best = max(items, key=lambda x: x[1], default=(None, 0))
    st["item_recorded"] = {
        "reached": best[1] > 0,
        "evidence": f"{best[1]} item(s) in {label(best[0], workspace, found)}" if best[0] else "no ledger",
    }
    marks = media_files(media, MARKER)
    st["medium_marked"] = {
        "reached": bool(marks),
        "evidence": "markers on " + ", ".join(f"{m}:{p}" for m, p in marks) if marks else "no medium carries a .code-pantry-target",
    }
    snaps = [(m, p) for m, p in media_files(media, "ledger.yaml") if os.path.basename(os.path.dirname(p)) == "manifests"]
    st["ledger_on_medium"] = {
        "reached": bool(snaps),
        "evidence": "ledger snapshot on " + ", ".join(f"{m}:{p}" for m, p in snaps) if snaps else "no manifests/ledger.yaml on any medium",
    }
    readable = []
    for m, p in media_files(media, "index.html"):
        if os.path.basename(os.path.dirname(p)) != "manifests":
            continue
        with open(os.path.join(media, m, "files", p), "rb") as f:
            body = f.read()
        if not EXTERNAL.search(body):
            readable.append(f"{m}:{p}")
    st["kit_readable"] = {
        "reached": bool(readable),
        "evidence": "a self-contained index on " + ", ".join(readable) if readable else "no manifests/index.html without outside references on any medium",
    }
    return st


def main():
    if len(sys.argv) != 3:
        print(json.dumps({"error": "usage: stages.py <workspace> <found>"}))
        return
    print(json.dumps({"stages": stages(sys.argv[1], sys.argv[2])}))


if __name__ == "__main__":
    main()
