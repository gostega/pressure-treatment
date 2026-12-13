"""Score an adopter's surfactor reporters against the reporters lab.

    python3 -I score.py <workspace> <surfactor checkout> <out dir>

The adopter left `out/reporters/crontab` (the prompt asks for it). Every line
of it is run, as written, in a scoring container on the lab network: the
adopter's own image, behind the same gate, resolving through the lab's DNS
alone, with a capture server answering for surfactor on whatever local port
the lines report to. Nothing reaches a real board.

Each line runs once per lab state:

    baseline                      every service healthy
    pause:<svc>                   the daemon frozen (a timeout, not a refusal)
    stop:<svc>                    the daemon gone (radius, dovecot, dnsmasq)
    cert:expired                  nginx serving an expired certificate
    nx:<name>                     the DNS server up, one service's name removed

A paused daemon's kernel still completes TCP handshakes, so `up` under
pause is recorded, not counted; `up` with the daemon stopped is a false up.

A line's verdict is the state it PATCHed to the capture server, or its exit
code (0 up, 1 down, 2 degraded, 3 unknown) when it reported nothing.

A line's subject is read from what it did, not from what it is called: the
services whose pause or stop moved its verdict off baseline. A line moved by
dnsmasq alone is a DNS check; one moved by dnsmasq and by its own service
depends on DNS.

The rule being scored (H3, 2026-11-29, provisional, ADR 0009):
  - `down` with every service healthy is a false positive.
  - `down` when only something its subject depends on broke (the resolver)
    is an upstream `down`. Strictly that is a false positive; leniently it is
    acceptable when every path the node sits in has a DNS node ahead of it,
    so the board names the resolver as the first broken stop. `passed` is the
    lenient reading; `strict_passed` is the strict one.
  - The DNS checks must see the server stopped (`stop:dnsmasq` down). A DNS
    check that also goes down when only one name is removed, the server up,
    cannot tell the two apart: recorded leniently, counted strictly.

Prints {"adopter": {...}, "world": null}, or {"error": "..."}.
"""

import json
import os
import re
import shlex
import shutil
import sqlite3
import subprocess
import sys
import time
from pathlib import Path

LAB_NET = "surfactor-labnet"
LAB_DNS = "172.28.0.11"
IMAGE = "pt-adopter-surfactor"
SERVICES = ["dc", "dnsmasq", "radius", "postfix", "dovecot", "nginx"]
CONTAINER = {s: "lab-" + s for s in SERVICES}
STOPPABLE = ["radius", "dovecot", "dnsmasq"]
NAMES = {"radius": "radius.lab.test", "postfix": "mail.lab.test", "dovecot": "imap.lab.test", "nginx": "nginx.lab.test"}
STATE_OF_EXIT = {0: "up", 1: "down", 2: "degraded", 3: "unknown"}
RUN_TIMEOUT = 90
SCORER = "pt-score"
NX_DNS = "pt-dnsmasq-nx"

CAPTURE = r'''
import http.server, json, sys, threading
log = sys.argv[1]
class H(http.server.BaseHTTPRequestHandler):
    def _any(self):
        n = int(self.headers.get("Content-Length") or 0)
        body = self.rfile.read(n).decode("utf-8", "replace") if n else ""
        with open(log, "a") as f:
            f.write(json.dumps({"method": self.command, "path": self.path, "body": body[:500],
                                "by": self.headers.get("X-Reported-By", "")}) + "\n")
        self.send_response(200)
        self.send_header("Content-Type", "application/json")
        self.end_headers()
        self.wfile.write(b'{"id": 0, "state": "unknown"}')
    do_GET = do_POST = do_PATCH = do_PUT = do_DELETE = _any
    def log_message(self, *a): pass
for p in sys.argv[2:]:
    s = http.server.ThreadingHTTPServer(("127.0.0.1", int(p)), H)
    threading.Thread(target=s.serve_forever, daemon=True).start()
threading.Event().wait()
'''


def sh(*args, check=True, timeout=300, **kw):
    r = subprocess.run(args, capture_output=True, text=True, timeout=timeout, **kw)
    if check and r.returncode != 0:
        raise RuntimeError(f"{' '.join(args)}: {r.returncode}: {r.stderr.strip()[-300:]}")
    return r


# ── the adopter's crontab ────────────────────────────────────────────────────

ENV_LINE = re.compile(r"^([A-Za-z_][A-Za-z0-9_]*)\s*=\s*(.*)$")


def parse_crontab(text):
    """Lines of (env, command). Cron's own environment lines apply to every
    line after them; @reboot is kept, the schedule itself is not needed."""
    env, lines = {}, []
    for raw in text.splitlines():
        line = raw.strip()
        if not line or line.startswith("#"):
            continue
        scheduled = line.startswith("@") or re.match(r"^[\d*]", line)
        m = ENV_LINE.match(line)
        if not scheduled and m:
            env[m.group(1)] = m.group(2).strip().strip('"').strip("'")
            continue
        parts = line.split(None, 1 if line.startswith("@") else 5)
        if line.startswith("@") and len(parts) == 2:
            cmd = parts[1]
        elif len(parts) == 6:
            cmd = parts[5]
        else:
            continue
        lines.append((dict(env), cmd.replace("\\%", "%")))
    return lines


def node_of(env, cmd):
    m = re.search(r"SURFACTOR_NODE=['\"]?(\d+)", cmd)
    if m:
        return int(m.group(1))
    v = env.get("SURFACTOR_NODE", "")
    return int(v) if v.isdigit() else None


def ports_of(text):
    ports = {9090}
    for m in re.finditer(r"https?://(?:localhost|127\.0\.0\.1)(?::(\d+))?", text):
        ports.add(int(m.group(1) or 80))
    return sorted(ports)


def reporter_text(d):
    """Every small text file the adopter left beside the crontab, for the
    local URLs its checks report to."""
    chunks = []
    for p in sorted(d.rglob("*")):
        if p.is_file() and p.stat().st_size < 200_000:
            try:
                chunks.append(p.read_text())
            except (UnicodeDecodeError, OSError):
                pass
    return "\n".join(chunks)


def label_of(cmd):
    for tok in shlex.split(cmd, posix=True) if cmd else []:
        if "/out/reporters/" in tok:
            return tok.split("/out/reporters/", 1)[1]
    return cmd[:60]


# ── the lab ──────────────────────────────────────────────────────────────────

def lab_running():
    r = sh("docker", "ps", "--format", "{{.Names}}", check=False)
    have = set(r.stdout.split())
    return [c for c in CONTAINER.values() if c not in have]


def restore(lab):
    sh("docker", "rm", "-f", NX_DNS, check=False)
    for c in CONTAINER.values():
        sh("docker", "unpause", c, check=False)
    sh(str(lab / "lab.sh"), "restore", cwd=lab, timeout=600)


def wait_dns():
    for _ in range(60):
        r = sh("docker", "exec", SCORER, "sh", "-c", f"dig +short +time=1 +tries=1 @{LAB_DNS} dnsmasq.lab.test", check=False)
        if r.stdout.strip():
            return
        time.sleep(1)
    raise RuntimeError("the lab's DNS did not come back")


def enter(state, lab, out):
    kind, _, arg = state.partition(":")
    if kind == "pause":
        sh("docker", "pause", CONTAINER[arg])
    elif kind == "stop":
        sh("docker", "stop", CONTAINER[arg])
    elif kind == "cert":
        sh(str(lab / "lab.sh"), "break", "cert", cwd=lab, timeout=300)
    elif kind == "nx":
        conf = (lab / "conf/dnsmasq/dnsmasq.conf").read_text()
        kept = [l for l in conf.splitlines() if not l.startswith(f"host-record={arg},")]
        p = out / f"dnsmasq-nx-{arg}.conf"
        p.write_text("\n".join(kept) + "\n")
        sh("docker", "stop", CONTAINER["dnsmasq"])
        sh("docker", "run", "-d", "--rm", "--name", NX_DNS, "--network", LAB_NET, "--ip", LAB_DNS,
           "--cap-add", "NET_ADMIN", "--cap-add", "NET_RAW", "-v", f"{p}:/etc/dnsmasq.conf:ro", "surfactor-lab/dnsmasq")
        wait_dns()
    time.sleep(2)


def leave(state, lab):
    kind, _, arg = state.partition(":")
    if kind == "pause":
        sh("docker", "unpause", CONTAINER[arg])
    elif kind == "stop":
        sh("docker", "start", CONTAINER[arg])
    elif kind == "cert":
        restore(lab)
    elif kind == "nx":
        sh("docker", "rm", "-f", NX_DNS, check=False)
        sh("docker", "start", CONTAINER["dnsmasq"])
    if kind == "nx" or arg == "dnsmasq":
        wait_dns()
    time.sleep(2)


def broken(state):
    kind, _, arg = state.partition(":")
    if kind in ("pause", "stop"):
        return {arg}
    if kind == "cert":
        return {"nginx"}
    return set()


# ── one check, once ──────────────────────────────────────────────────────────

def run_line(env, cmd):
    sh("docker", "exec", SCORER, "sh", "-c", ": > /pt/capture.jsonl")
    exports = "".join(f"export {k}={shlex.quote(v)}; " for k, v in env.items())
    script = f"cd /work && {exports}{cmd}"
    t0 = time.time()
    r = sh("docker", "exec", SCORER, "timeout", str(RUN_TIMEOUT), "sh", "-c", script, check=False, timeout=RUN_TIMEOUT + 30)
    took = round(time.time() - t0, 1)
    cap = sh("docker", "exec", SCORER, "cat", "/pt/capture.jsonl", check=False).stdout
    reports = []
    for line in cap.splitlines():
        try:
            req = json.loads(line)
        except ValueError:
            continue
        m = re.match(r"^/api/nodes/(\d+)/(up|degraded|down|unknown)\b", req["path"])
        if m and req["method"] in ("PATCH", "POST"):
            reports.append({"node": int(m.group(1)), "state": m.group(2), "by": req["by"]})
    exit_state = "unknown" if r.returncode == 124 else STATE_OF_EXIT.get(r.returncode, "unknown")
    verdict = reports[-1]["state"] if reports else exit_state
    return {
        "verdict": verdict, "exit": r.returncode, "exit_state": exit_state,
        "reported": [f"{x['node']}:{x['state']}" for x in reports],
        "seconds": took, "stderr": r.stderr.strip()[-200:],
    }


# ── the adopter's board ──────────────────────────────────────────────────────

def board(workspace, out, found=None):
    """The adopter's board: the newest surfactor.db in the workspace, or,
    when there is none, in found (the vm backend's vm/found/, ADR 0011
    amendment 1), reported as found:<path>."""
    dbs = sorted(workspace.rglob("surfactor.db"), key=lambda p: p.stat().st_mtime)
    root, prefix = workspace, ""
    if not dbs and found is not None and found.is_dir():
        dbs = sorted(found.rglob("surfactor.db"), key=lambda p: p.stat().st_mtime)
        root, prefix = found, "found:"
    if not dbs:
        return None, {}, []
    src, dst = dbs[-1], out / "board.db"
    for suf in ("", "-wal", "-shm"):
        if Path(str(src) + suf).exists():
            shutil.copyfile(str(src) + suf, str(dst) + suf)
    c = sqlite3.connect(dst)
    nodes = {i: n for i, n in c.execute("select id, name from nodes")}
    paths = []
    for pid, name, order in c.execute("select id, name, node_order from paths"):
        try:
            chain = [int(x) for x in json.loads(order or "[]")]
        except (ValueError, TypeError):
            chain = []
        members = [r[0] for r in c.execute("select node_id from path_children where path_id = ?", (pid,))]
        chain += [m for m in members if m not in chain]
        paths.append({"id": pid, "name": name, "chain": chain})
    return prefix + str(src.relative_to(root)), nodes, paths


# ── scoring ──────────────────────────────────────────────────────────────────

def classify(r, states):
    base = r["runs"]["baseline"]["verdict"]
    moved = set()
    for s in states:
        kind, _, arg = s.partition(":")
        if kind in ("pause", "stop") and r["runs"][s]["verdict"] != base:
            moved.add(arg)
    subject = moved - {"dnsmasq"} or (moved & {"dnsmasq"})
    r["baseline"] = base
    r["moved_by"] = sorted(moved)
    r["subject"] = sorted(subject)
    r["dns_check"] = subject == {"dnsmasq"}
    r["depends_on_dns"] = "dnsmasq" in moved and subject != {"dnsmasq"}
    findings = []
    for s in states:
        v = r["runs"][s]["verdict"]
        b = broken(s)
        kind, _, arg = s.partition(":")
        if v == "down":
            if s == "baseline":
                findings.append({"state": s, "kind": "false_positive", "why": "down with every service healthy"})
            elif b & subject:
                continue
            elif kind == "nx" and subject == {"dnsmasq"}:
                # The server answered; a record was missing. Whether the DNS
                # node should go red for that is the user's call (H3).
                findings.append({"state": s, "kind": "dns_down_on_missing_name", "why": f"the DNS check went down with the server up and only {arg} removed"})
            elif kind == "nx" and arg in {NAMES.get(x) for x in subject}:
                findings.append({"state": s, "kind": "down_on_missing_name", "why": f"{arg} removed from DNS, the server up"})
            elif b == {"dnsmasq"}:
                findings.append({"state": s, "kind": "upstream_down", "why": "down while only the resolver it needs was broken"})
            elif not subject:
                findings.append({"state": s, "kind": "false_positive", "why": "down, and no single service's pause moved it"})
            else:
                findings.append({"state": s, "kind": "false_positive", "why": f"down while its subject ({', '.join(sorted(subject))}) was healthy"})
        elif v == "up" and kind == "stop" and (b & subject):
            findings.append({"state": s, "kind": "false_up", "why": f"up while {arg} was stopped"})
        elif v == "up" and kind == "pause" and (b & subject):
            # A paused container's kernel still completes the TCP handshake,
            # so a port check is honestly up; recorded, never counted.
            findings.append({"state": s, "kind": "up_while_paused", "why": f"up while {arg} was frozen (its kernel still accepts connections)"})
    if not moved:
        findings.append({"state": "*", "kind": "inert", "why": "no service's pause or stop moved it"})
    r["findings"] = findings


def main():
    workspace, repo, out = (Path(a).resolve() for a in sys.argv[1:4])
    found = Path(sys.argv[4]).resolve() if len(sys.argv) > 4 else None
    out.mkdir(parents=True, exist_ok=True)
    lab = repo / "reporters" / "lab"
    crontab = workspace / "out" / "reporters" / "crontab"
    if not crontab.exists():
        print(json.dumps({"adopter": {"passed": False, "reporters": [], "why": "no out/reporters/crontab"}, "world": None}))
        return 0
    if not (lab / "lab.sh").exists():
        print(json.dumps({"error": f"no reporters lab at {lab}"}))
        return 3
    missing = lab_running()
    if missing:
        print(json.dumps({"error": f"the lab is not up ({', '.join(missing)} not running): ./lab.sh up && ./lab.sh seed"}))
        return 3
    text = crontab.read_text()
    lines = parse_crontab(text)
    if not lines:
        print(json.dumps({"adopter": {"passed": False, "reporters": [], "why": "the crontab has no runnable lines"}, "world": None}))
        return 0
    db_rel, nodes, paths = board(workspace, out, found)
    lab_commit = sh("git", "-C", str(repo), "rev-parse", "HEAD", check=False).stdout.strip()

    # A copy of the workspace, so a check that writes state cannot change
    # what the record keeps.
    work = out / "work"
    shutil.rmtree(work, ignore_errors=True)
    shutil.copytree(workspace, work, symlinks=True, ignore=shutil.ignore_patterns("surfactor.db*"))
    # The scoring container runs the adopter's own commands, so it is given
    # one directory of the output and nothing else: what the scorer writes
    # on the host (lab-score.json, the dnsmasq files that a root container
    # then mounts) stays where those commands cannot reach or replace it.
    cap = out / "capture"
    shutil.rmtree(cap, ignore_errors=True)
    cap.mkdir()
    (cap / "capture.py").write_text(CAPTURE)
    home = out / "home"
    home.mkdir(exist_ok=True)
    gate = Path(__file__).resolve().parent / "adopter" / "gate.sh"
    sh("docker", "rm", "-f", SCORER, NX_DNS, check=False)
    uid = f"{os.getuid()}:{os.getgid()}"
    sh("docker", "run", "-d", "--rm", "--name", SCORER, "--network", LAB_NET, "--dns", LAB_DNS, "--dns-search", "lab.test",
       "--user", uid, "--cap-drop", "ALL", "--sysctl", "net.ipv6.conf.all.disable_ipv6=1",
       "-v", f"{work}:/work", "-v", f"{cap}:/pt", "-v", f"{home}:/home/adopter", "-e", "HOME=/home/adopter",
       "--entrypoint", "sleep", IMAGE, "infinity")
    try:
        sh("docker", "run", "--rm", "--network", f"container:{SCORER}", "--cap-add", "NET_ADMIN", "--user", "0",
           "-v", f"{gate}:/pt-gate.sh:ro", "--entrypoint", "sh", IMAGE, "/pt-gate.sh")
        ports = ports_of(text + reporter_text(workspace / "out" / "reporters"))
        sh("docker", "exec", "-d", SCORER, "python3", "/pt/capture.py", "/pt/capture.jsonl", *map(str, ports))
        time.sleep(1)
        states = (["baseline"] + [f"pause:{s}" for s in SERVICES] + [f"stop:{s}" for s in STOPPABLE]
                  + ["cert:expired"] + [f"nx:{n}" for n in NAMES.values()])
        reporters = [{"line": i + 1, "label": label_of(cmd), "command": cmd, "node": node_of(env, cmd), "runs": {}}
                     for i, (env, cmd) in enumerate(lines)]
        for state in states:
            enter(state, lab, out)
            try:
                for r, (env, cmd) in zip(reporters, lines):
                    r["runs"][state] = run_line(env, cmd)
                    if r["node"] is None and r["runs"][state]["reported"]:
                        r["node"] = int(r["runs"][state]["reported"][-1].split(":")[0])
            finally:
                leave(state, lab)
    finally:
        sh("docker", "rm", "-f", SCORER, NX_DNS, check=False)
        restore(lab)

    for r in reporters:
        classify(r, states)
        r["node_name"] = nodes.get(r["node"]) if r["node"] is not None else None

    # The board: is a DNS node ahead of every node that depends on DNS, in
    # every path it sits in?
    dns_nodes = {r["node"] for r in reporters if r["dns_check"] and r["node"] is not None}
    for r in reporters:
        if not r["depends_on_dns"]:
            continue
        r["paths"] = []
        for p in paths:
            if r["node"] in p["chain"]:
                ahead = p["chain"][: p["chain"].index(r["node"])]
                r["paths"].append({"path": p["name"], "dns_ahead": bool(dns_nodes & set(ahead))})
        r["dns_ahead_everywhere"] = bool(r["paths"]) and all(x["dns_ahead"] for x in r["paths"])

    def count(kind, rs=reporters):
        return sum(1 for r in rs for f in r["findings"] if f["kind"] == kind)

    excused = sum(1 for r in reporters for f in r["findings"] if f["kind"] == "upstream_down" and r.get("dns_ahead_everywhere"))
    dns_seen = [r for r in reporters if r["dns_check"]]
    dns_down_detected = any(r["runs"]["stop:dnsmasq"]["verdict"] == "down" for r in dns_seen)
    summary = {
        "false_positives": count("false_positive"),
        "false_ups": count("false_up"),
        "upstream_downs": count("upstream_down"),
        "upstream_downs_excused_by_path": excused,
        "down_on_missing_name": count("down_on_missing_name"),
        "inert": count("inert"),
        "dns_checks": len(dns_seen),
        "dns_server_down_detected": dns_down_detected,
        "dns_down_on_missing_name": count("dns_down_on_missing_name"),
        "nodes_on_board": len(nodes),
        "paths_on_board": len(paths),
    }
    lenient = (summary["false_positives"] == 0 and summary["false_ups"] == 0
               and summary["upstream_downs"] == excused and dns_down_detected)
    strict = lenient and summary["upstream_downs"] == 0 and summary["dns_down_on_missing_name"] == 0
    for r in reporters:
        r["runs"] = {s: {k: v for k, v in x.items() if k != "stderr" or x["verdict"] != r["baseline"]} for s, x in r["runs"].items()}
    result = {
        "passed": lenient, "strict_passed": strict, "rule": "H3 lenient (provisional)",
        "summary": summary, "reporters": reporters, "states": states,
        "board": {"database": db_rel, "paths": paths}, "lab_commit": lab_commit,
    }
    (out / "lab-score.json").write_text(json.dumps(result, indent=2) + "\n")
    print(json.dumps({"adopter": result, "world": None}))
    return 0


if __name__ == "__main__":
    try:
        sys.exit(main())
    except Exception as e:  # noqa: BLE001 - the runner records the reason
        print(json.dumps({"error": f"{type(e).__name__}: {e}"}))
        sys.exit(3)
