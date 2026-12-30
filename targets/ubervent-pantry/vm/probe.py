#!/usr/bin/python3
"""What Ubervent holds after the run, read from its database, whether it still
answers, and what was held up to the phone. Reports; stages.py judges."""
import json
import os
import sqlite3
import urllib.request

DB_DIR = "/home/admin/ubervent/data"
out = {"answering": False, "nodes": [], "products": [], "variants": [], "barcodes": [], "held": [],
       "operators": [], "events": [], "wanted": [], "audits": []}
try:
    with urllib.request.urlopen("http://127.0.0.1:8080/healthz", timeout=5) as r:
        out["answering"] = r.status == 200
except OSError:
    pass


def rows(c, table):
    c.row_factory = sqlite3.Row
    return [dict(r) for r in c.execute(f"select * from {table}")]


for name in sorted(os.listdir(DB_DIR)):
    if not name.endswith((".db", ".sqlite", ".sqlite3")):
        continue
    c = sqlite3.connect(f"file:{DB_DIR}/{name}?mode=ro", uri=True)
    tables = {r[0] for r in c.execute("select name from sqlite_master")}
    if "node" not in tables:
        continue
    out["nodes"], stock, codes = rows(c, "node"), rows(c, "stock"), rows(c, "code")
    for n in out["nodes"]:
        n["stock"] = {s["place_id"]: s["qty"] for s in stock if s["node_id"] == n["id"]}
        n["keep"] = {s["place_id"]: s["low_threshold"] for s in stock if s["node_id"] == n["id"] and s.get("low_threshold")}
        n["codes"] = [k["code"] for k in codes if k["node_id"] == n["id"]]
    for key, table in (("products", "product"), ("variants", "variant"), ("barcodes", "barcode"),
                       ("operators", "operator"), ("wanted", "wanted"), ("audits", "audit")):
        if table in tables:
            out[key] = rows(c, table)
    if "event" in tables:
        out["events"] = [dict(r) for r in c.execute("select kind, entity_id, actor_id, occurred_at, recorded_at, payload from event order by seq")]
if os.path.exists("/var/lib/hands/log.jsonl"):
    with open("/var/lib/hands/log.jsonl") as f:
        out["held"] = [json.loads(line) for line in f]
print(json.dumps(out))
