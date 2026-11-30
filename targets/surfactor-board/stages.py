"""The surfactor-board target's instance check (ADR 0010).

    python3 -I stages.py <url> <out-dir>

Runs against surfactor started on a sanitised copy of the adopter's
database. Reads the board through its public API and prints
{"stages": {...}} or {"error"}, as targets/surfactor/stages.py does, whose
stages it reuses. Then, because the replay changes the board, and only
then, it runs replay.py against the same instance and writes
<out-dir>/board-score.json for the scorer.
"""

import importlib.util
import json
import os
import sys

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, HERE)

import replay  # noqa: E402


def _surfactor_stages():
    spec = importlib.util.spec_from_file_location("surfactor_stages", os.path.join(HERE, "..", "surfactor", "stages.py"))
    mod = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(mod)
    return mod


def board_stages(nodes, paths, estate):
    out = _surfactor_stages().board_stages(nodes, paths)
    out.pop("reporter_reported", None)  # not this route's job (ADR 0010)

    systems = estate["nodes"]
    tags = {s["config_id"] for s in systems}
    carried = {(n.get("config_id") or "").strip() for n in nodes} & tags
    out["assets_tagged"] = {
        "reached": carried == tags,
        "evidence": f"{len(carried)} of {len(tags)} asset tags from the register are on board nodes"
                    + (f"; missing {', '.join(sorted(tags - carried))}" if carried != tags else ""),
    }

    dns_ids = {x for p in estate["paths"] for x in (p.get("substrate") or [])}
    node_system = {n["id"]: replay.map_node(n, systems)[0] for n in nodes}
    with_dns, first = [], []
    for p in paths:
        chain = [node_system.get(c["id"]) for c in replay.children(p)]
        if any(s in dns_ids for s in chain):
            with_dns.append(p)
            if chain and chain[0] in dns_ids:
                first.append(p)
    out["dns_in_paths"] = {
        "reached": bool(paths) and len(with_dns) == len(paths),
        "evidence": f"{len(with_dns)} of {len(paths)} paths hold the DNS server's node, {len(first)} of them first",
    }
    return out


def main():
    if len(sys.argv) != 3:
        print(json.dumps({"error": "usage: stages.py <url> <out-dir>"}))
        return 0
    base, out_dir = sys.argv[1].rstrip("/"), sys.argv[2]
    try:
        with open(os.path.join(HERE, "estate.json")) as f:
            estate = json.load(f)
        nodes = replay.call("GET", base + "/api/nodes")
        paths = replay.call("GET", base + "/api/paths")
    except Exception as e:  # noqa: BLE001 - any failure is the checker's error
        print(json.dumps({"error": f"surfactor API: {e}"}))
        return 0
    stages = board_stages(nodes, paths, estate)
    replay.run(base, os.path.join(HERE, "estate.json"), out_dir, os.environ.get("PT_INSTANCE_URL", ""))
    print(json.dumps({"stages": stages}))
    return 0


if __name__ == "__main__":
    sys.exit(main())
