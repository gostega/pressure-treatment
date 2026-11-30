"""The surfactor-board replay scorer (ADR 0010).

    python3 -I replay.py run <url> <estate.json> <out-dir>
    python3 -I replay.py report <board-score.json>

`run` replays the estate's outages through the throwaway surfactor that
`pt record` started on a sanitised copy of the adopter's database: for each
window it reports every board node mapped to an estate system as that
system's state (every other node up), reads the paths back, and compares
them with the estate's truth. It writes <out-dir>/board-score.json. It is
called from stages.py, the instance check, after the stages are read,
because its reports change the board. It refuses any URL but the one the
instance check chose (PT_INSTANCE_URL), on 127.0.0.1, and sends nothing
through a proxy or a redirect.

`report` is the target's scorer: it prints the file `run` wrote as
{"adopter": ..., "world": null}, or {"error": ...}.

Red is `down`. A path is matched to the estate path whose systems it covers
best; a node is matched to a system by config_id (the asset tag), then by
the system's host or address in its target, name or description.
"""

import json
import os
import re
import sys
import urllib.error
import urllib.parse
import urllib.request

REPORTER = "pt-replay"
FINDINGS = ("missing_dns_in_path", "false_red", "missed_red", "unmapped_node", "unmatched_path")


class Refused(Exception):
    """The URL is not the throwaway instance's."""


def guard(base, expected):
    """base must be exactly the URL the instance check chose, on loopback."""
    if not expected:
        raise Refused("PT_INSTANCE_URL is not set: replay only runs under the instance check")
    u, e = urllib.parse.urlsplit(base), urllib.parse.urlsplit(expected)
    if u.scheme != "http" or u.hostname != "127.0.0.1" or not u.port:
        raise Refused(f"{base}: not http://127.0.0.1:<port>")
    if (u.hostname, u.port) != (e.hostname, e.port) or e.hostname != "127.0.0.1":
        raise Refused(f"{base}: not the instance the check started ({expected})")
    return f"http://127.0.0.1:{u.port}"


class _NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, *a, **k):
        return None


# No proxy from the environment, no redirects: a request goes to the
# guarded address or nowhere.
_opener = urllib.request.build_opener(urllib.request.ProxyHandler({}), _NoRedirect())


def call(method, url):
    req = urllib.request.Request(url, method=method, headers={"Accept": "application/json", "X-Reported-By": REPORTER})
    with _opener.open(req, timeout=20) as r:
        return json.load(r)


# ---- matching --------------------------------------------------------------

def _mentions(text, needle):
    """needle appears in text as a whole host or address, not inside a
    longer one (172.28.0.1 is not in 172.28.0.10)."""
    if not text or not needle:
        return False
    return re.search(r"(?<![A-Za-z0-9.-])" + re.escape(needle.lower()) + r"(?![A-Za-z0-9-]|\.[A-Za-z0-9])", text.lower()) is not None


def map_node(node, systems):
    """(system id or None, how). config_id first; then host or address in
    target, then name, then description, the first field naming exactly one
    system winning."""
    cid = (node.get("config_id") or "").strip().lower()
    if cid:
        for s in systems:
            if s.get("config_id", "").lower() == cid:
                return s["id"], "config_id"
    for field in ("target", "name", "description"):
        hits = {s["id"] for s in systems
                if _mentions(node.get(field), s.get("host")) or _mentions(node.get(field), s.get("address"))}
        if len(hits) == 1:
            return hits.pop(), field
        if len(hits) > 1:
            return None, f"{field} names several systems: {', '.join(sorted(hits))}"
    return None, "no config_id, host or address of a system"


def children(path):
    return (path.get("edges") or {}).get("children") or []


def match_paths(estate_paths, board_paths, node_system):
    """For each estate path, the board path covering most of its systems
    (spine and substrate), then the fewest systems outside it, then the
    exact name, then the lowest id. A board path must hold the spine to be
    a candidate. Several estate paths may match one board path."""
    systems_of = {p["id"]: {node_system[c["id"]] for c in children(p) if node_system.get(c["id"])} for p in board_paths}
    out = {}
    for ep in estate_paths:
        want = set(ep["spine"]) | set(ep.get("substrate") or [])
        best = None
        for bp in board_paths:
            have = systems_of[bp["id"]]
            if not set(ep["spine"]) <= have:
                continue
            key = (-len(want & have), len(have - want), (bp.get("name") or "").strip().lower() != ep["name"].lower(), bp["id"])
            if best is None or key < best[0]:
                best = (key, bp)
        out[ep["id"]] = best[1] if best else None
    return out, systems_of


# ---- the estate's states ---------------------------------------------------

def states_at(estate, t):
    """Every system's state in force at t: up at the horizon's start, then
    its latest schedule entry at or before t. The schedule records changes
    only (two touching windows on one node are one transition), so nothing
    is assumed between windows, and the file's list order is not relied on
    (RFC 3339 UTC strings compare as times)."""
    st = {n["id"]: "up" for n in estate["nodes"]}
    latest = {}
    for e in estate["schedule"]:
        if e["t"] <= t and e["t"] >= latest.get(e["node"], ""):
            latest[e["node"]] = e["t"]
            st[e["node"]] = e["state"]
    return st


def windows(estate):
    """A baseline (all up, nothing impaired) and one window per truth entry."""
    yield {"id": "baseline", "at": estate["horizon"]["start"], "failed": [], "paths_impaired": []}
    for w in estate["truth"]:
        yield {"id": w["id"], "at": w["window_start"], "failed": w["failed"], "paths_impaired": w["paths_impaired"]}


# ---- the replay ------------------------------------------------------------

def replay(base, estate, expected_url):
    base = guard(base.rstrip("/"), expected_url)
    version = None
    try:
        with _opener.open(urllib.request.Request(base + "/api/version"), timeout=20) as r:
            version = r.read().decode(errors="replace").strip()[:80]
    except Exception:  # noqa: BLE001 - recorded as unknown
        pass
    nodes = call("GET", base + "/api/nodes")
    board_paths = call("GET", base + "/api/paths")
    systems = estate["nodes"]
    names = {s["id"]: s for s in systems}

    node_system, node_map = {}, []
    for n in sorted(nodes, key=lambda n: n["id"]):
        sid, how = map_node(n, systems)
        node_system[n["id"]] = sid
        node_map.append({"node": n["id"], "name": n.get("name", ""), "system": sid, "by": how})
    mapped = {sid for sid in node_system.values() if sid}

    findings = []
    for s in systems:
        if s["id"] not in mapped:
            findings.append({"kind": "unmapped_node", "system": s["id"], "config_id": s.get("config_id"),
                             "detail": "no board node carries this system's asset tag, host or address"})

    matched, systems_of = match_paths(estate["paths"], board_paths, node_system)
    path_map = []
    dns = [s["id"] for s in systems if s["id"] in {x for p in estate["paths"] for x in (p.get("substrate") or [])}]
    for ep in estate["paths"]:
        bp = matched[ep["id"]]
        if bp is None:
            findings.append({"kind": "unmatched_path", "path": ep["id"],
                             "detail": f"no board path holds {', '.join(ep['spine'])}"})
            path_map.append({"path": ep["id"], "board_path": None})
            continue
        order = [node_system.get(c["id"]) for c in children(bp)]
        have = systems_of[bp["id"]]
        entry = {"path": ep["id"], "board_path": bp["id"], "board_name": bp.get("name", ""),
                 "chain": order, "covers": sorted(have & (set(ep["spine"]) | set(ep.get("substrate") or []))),
                 "extra": sorted(have - set(ep["spine"]) - set(ep.get("substrate") or []))}
        for sub in ep.get("substrate") or []:
            if sub not in have:
                findings.append({"kind": "missing_dns_in_path" if sub in dns else "missing_substrate", "path": ep["id"],
                                 "board_path": bp["id"], "system": sub,
                                 "detail": f"{bp.get('name', '')!r} has no {names[sub]['name']} node, so it stays green when it is down"})
        entry["substrate_first"] = bool(order) and order[0] in set(ep.get("substrate") or [])
        path_map.append(entry)
    matched_ids = {bp["id"] for bp in matched.values() if bp}
    extra_paths = [{"board_path": p["id"], "name": p.get("name", "")} for p in board_paths if p["id"] not in matched_ids]

    detail = []
    for w in windows(estate):
        st = states_at(estate, w["at"])
        for n in nodes:
            sid = node_system[n["id"]]
            call("PATCH", f"{base}/api/nodes/{n['id']}/{st[sid] if sid else 'up'}")
        now = {p["id"]: p.get("state") for p in call("GET", base + "/api/paths")}
        rows = []
        for ep in estate["paths"]:
            bp = matched[ep["id"]]
            want = ep["id"] in w["paths_impaired"]
            row = {"path": ep["id"], "impaired": want, "board_path": bp["id"] if bp else None,
                   "board_state": now.get(bp["id"]) if bp else None}
            if bp is not None:
                red = row["board_state"] == "down"
                if want and not red:
                    row["finding"] = "missed_red"
                elif red and not want:
                    row["finding"] = "false_red"
                if "finding" in row:
                    findings.append({"kind": row["finding"], "window": w["id"], "path": ep["id"],
                                     "board_path": bp["id"], "board_state": row["board_state"]})
            rows.append(row)
        detail.append({"window": w["id"], "at": w["at"], "failed": w["failed"],
                       "states": {k: v for k, v in sorted(st.items()) if v != "up"}, "paths": rows})

    counts = {k: 0 for k in FINDINGS}
    for f in findings:
        counts[f["kind"]] = counts.get(f["kind"], 0) + 1
    return {
        "passed": not findings,
        "counts": counts,
        "surfactor_version": version,
        "estate": {"world": estate.get("world"), "seed": estate.get("seed"),
                   "supaverse_version": estate.get("supaverse_version")},
        "board": {"nodes": len(nodes), "paths": len(board_paths)},
        "node_map": node_map,
        "path_map": path_map,
        "board_paths_unmatched": extra_paths,
        "findings": findings,
        "windows": detail,
    }


def write(out_dir, result):
    p = os.path.join(out_dir, "board-score.json")
    with open(p, "w") as f:
        json.dump(result, f, indent=2, sort_keys=True)
        f.write("\n")
    return p


def run(base, estate_path, out_dir, expected_url):
    """Replay and write board-score.json; an error is written there too, so
    the scorer reports it instead of a stale file."""
    try:
        with open(estate_path) as f:
            estate = json.load(f)
        result = replay(base, estate, expected_url)
    except Exception as e:  # noqa: BLE001 - any failure is the replay's error
        result = {"error": f"replay: {type(e).__name__}: {e}"}
    return write(out_dir, result), result


def report(path):
    try:
        with open(path) as f:
            result = json.load(f)
    except FileNotFoundError:
        return {"error": f"no {os.path.basename(path)}: the replay runs in the instance check, so score with `pt record`"}
    if "error" in result:
        return {"error": result["error"]}
    return {"adopter": result, "world": None}


def main(argv):
    if len(argv) == 5 and argv[1] == "run":
        _, result = run(argv[2], argv[3], argv[4], os.environ.get("PT_INSTANCE_URL", ""))
        print(json.dumps({"passed": result.get("passed"), "counts": result.get("counts"), "error": result.get("error")}))
        return 0
    if len(argv) == 3 and argv[1] == "report":
        print(json.dumps(report(argv[2])))
        return 0
    print(__doc__, file=sys.stderr)
    return 2


if __name__ == "__main__":
    sys.exit(main(sys.argv))
