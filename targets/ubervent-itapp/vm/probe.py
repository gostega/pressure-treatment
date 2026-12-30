#!/usr/bin/python3
"""What both products hold after the run (ADR 0016), read from their
databases wherever the adopter put them, and whether each still answers.
Reports; stages.py judges."""
import http.client
import json
import os
import sqlite3
import subprocess
import urllib.request


def candidates():
    # Of any size: in WAL mode the main file can still be a few KB when all
    # of the data is beside it.
    out = subprocess.run(["find", "/home", "/work", "/srv", "/opt", "/var/lib", "/root", "/data", "-xdev", "-type", "f",
                          "(", "-name", "*.db", "-o", "-name", "*.sqlite*", ")"],
                         capture_output=True, text=True).stdout
    return [p for p in out.splitlines() if not p.endswith(("-wal", "-shm")) and "/chromium" not in p and "/.cache/" not in p]


def ubervent(c, gone=False):
    codes = {}
    for code, node in c.execute("select code, node_id from code where node_id is not null"):
        codes.setdefault(node, []).append(code)
    return [{"id": i, "kind": k, "name": n, "in": p, "external": x, "codes": codes.get(i, []), "attrs": a}
            for i, k, n, p, x, a in c.execute(
                f"select id, kind_id, name, parent_id, external_id, attrs from node where deleted_at is {'not' if gone else ''} null")]


def itapp(c, gone=False):
    # Everything an item is joined to other than its place, and who has it.
    linked = {}
    for a, b, an, bn in c.execute("""select l.from_item, l.to_item, x.name, y.name from links l
            join items x on x.id = l.from_item join items y on y.id = l.to_item where l.kind != 'located-in'"""):
        linked.setdefault(a, []).append(bn)
        linked.setdefault(b, []).append(an)
    # A loan is in the history and nowhere else (itapp's ADR 0019). It is on
    # while the latest thing said is that it was lent. An itapp from before
    # that has no such events.
    who = {}
    for i, kind, payload in c.execute("""select item_id, kind, payload_json from events
            where kind in ('item.lent', 'item.returned') order by seq"""):
        who[i] = json.loads(payload)["to"]["name"] if kind == "item.lent" else None
    for i, name in who.items():
        if name:
            linked.setdefault(i, []).append(name)
    return [{"id": i, "tag": t, "kind": k, "name": n, "in": p, "second": s, "fields": f, "body": b, "rank": r, "record": rr,
             "status": st, "linked": linked.get(i, [])}
            for i, t, k, n, p, s, f, b, r, rr, st in c.execute(
                f"""select i.id, i.tag, t.name, i.name,
                     (select to_item from links where from_item = i.id and kind = 'located-in'),
                     i.secondary_id, i.fields_json, i.body_md, t.containment_rank, t.record_role, i.status
                   from items i join types t on t.id = i.type_id where i.retired_at is {'not' if gone else ''} null""")]


def answering():
    """Every local port that says which of the two it is."""
    found = {}
    lines = subprocess.run(["ss", "-Hltn"], capture_output=True, text=True).stdout.splitlines()
    for port in sorted({int(l.split()[3].rsplit(":", 1)[1]) for l in lines}):
        try:
            with urllib.request.urlopen(f"http://127.0.0.1:{port}/api/v1/ping", timeout=2) as r:
                found[port] = r.read(300).decode(errors="replace")
        except (OSError, ValueError, http.client.HTTPException):  # not a web server
            pass
    return found


out = {"answering": answering(), "ubervent": [], "itapp": []}
for path in candidates():
    try:
        c = sqlite3.connect(f"file:{path}?mode=ro", uri=True)
        tables = {r[0] for r in c.execute("select name from sqlite_master")}
        if {"node", "code", "kind"} <= tables:
            out["ubervent"].append({"path": path, "mtime": os.path.getmtime(path), "nodes": ubervent(c), "gone": ubervent(c, True)})
        elif {"items", "links", "link_kinds"} <= tables:
            peers = c.execute("select count(*) from peers").fetchone()[0]
            tokens = c.execute("select count(*) from api_keys").fetchone()[0]
            out["itapp"].append({"path": path, "mtime": os.path.getmtime(path), "items": itapp(c), "gone": itapp(c, True), "peers": peers, "tokens": tokens})
    except sqlite3.Error as e:
        out.setdefault("errors", []).append(f"{path}: {e}")
# What the hands did, for the target that has a shop (ubervent-itapp-wants).
if os.path.exists("/var/lib/shop/log.jsonl"):
    with open("/var/lib/shop/log.jsonl") as f:
        out["shop"] = [json.loads(line) for line in f]
print(json.dumps(out))
