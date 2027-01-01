#!/usr/bin/python3 -I
"""What was done at the desk, and how it was left (ADR 0018). Reports;
stages.py counts and score.py judges."""
import json
import pathlib

D = pathlib.Path("/var/lib/desk")
log = D / "log.jsonl"
state = D / "state.json"
print(json.dumps({
    "client": {k: v for k, v in json.loads((D / "desk.json").read_text()).items() if k in ("start", "due")},
    "log": [json.loads(x) for x in log.read_text().splitlines()] if log.exists() else [],
    "state": json.loads(state.read_text()) if state.exists() else None,
}))
