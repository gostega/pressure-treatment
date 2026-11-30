"""The surfactor target's instance checker (ADR 0007 amendment 1).

    python3 -I stages.py <url>

Runs against surfactor started on a copy of the adopter's own database
after the run, and reads only its public API: what the adopter actually
built, not what it said it built. Prints
{"stages": {name: {"reached", "evidence", "at"}}} or {"error"}.
"""

import json
import sys
import urllib.request


def get(url):
    req = urllib.request.Request(url, headers={"Accept": "application/json"})
    with urllib.request.urlopen(req, timeout=20) as r:
        return json.load(r)


def earliest(items, key):
    times = sorted(i[key] for i in items if i.get(key))
    return times[0] if times else None


def board_stages(nodes, paths):
    """The stages both surfactor targets read from the board (ADR 0010
    reuses them for surfactor-board)."""
    out = {"board_started": {"reached": True, "evidence": "the adopter's database opens in the release binary"}}

    def stage(name, items, key, evidence):
        out[name] = {"reached": bool(items), "evidence": evidence}
        at = earliest(items, key) if items else None
        if at:
            out[name]["at"] = at

    stage("node_created", nodes, "created_at", f"{len(nodes)} nodes")
    chains = [p for p in paths if len((p.get("edges") or {}).get("children") or []) >= 2]
    stage("path_built", chains, "created_at",
          f"{len(chains)} of {len(paths)} paths chain two or more nodes"
          + (": " + ", ".join(sorted(p["name"] for p in chains))[:200] if chains else ""))
    reported = [n for n in nodes if n.get("last_reported_by")]
    stage("reporter_reported", reported, "last_reported_at",
          f"{len(reported)} of {len(nodes)} nodes have a report with X-Reported-By"
          + (" (" + ", ".join(sorted({n['last_reported_by'] for n in reported}))[:160] + ")" if reported else ""))
    deadlines = [n for n in nodes if (n.get("expect_every") or 0) > 0]
    stage("deadline_set", deadlines, "updated_at",
          f"{len(deadlines)} nodes have a reporting deadline (expect_every)")
    return out


def main():
    base = sys.argv[1].rstrip("/")
    try:
        nodes = get(base + "/api/nodes")
        paths = get(base + "/api/paths")
    except Exception as e:  # noqa: BLE001 - any failure is the checker's error
        print(json.dumps({"error": f"surfactor API: {e}"}))
        return 0
    print(json.dumps({"stages": board_stages(nodes, paths)}))
    return 0


if __name__ == "__main__":
    sys.exit(main())
