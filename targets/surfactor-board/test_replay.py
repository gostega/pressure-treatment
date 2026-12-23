"""Tests for the surfactor-board replay, stages and sanitise step, against a
fake surfactor served in-process (stdlib http.server). The fake keeps
surfactor's rollup rule (pkg/store/store.go calcState): any child down is
down, else any degraded is degraded, else any up is up, else unknown.

    python3 -m unittest discover -s targets/surfactor-board -p 'test_*.py'
"""

import copy
import json
import os
import re
import sqlite3
import sys
import tempfile
import threading
import unittest
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, HERE)

import replay  # noqa: E402
import sanitize  # noqa: E402
import stages  # noqa: E402

with open(os.path.join(HERE, "estate.json")) as f:
    ESTATE = json.load(f)

TAG = {n["id"]: n["config_id"] for n in ESTATE["nodes"]}


def rollup(states):
    if "down" in states:
        return "down"
    if "degraded" in states:
        return "degraded"
    return "up" if "up" in states else "unknown"


class FakeSurfactor:
    """nodes: [{name, config_id?, target?, description?}]; paths:
    [(name, [node index, ...])] in chain order."""

    def __init__(self, nodes, paths):
        self.nodes = [dict(n, id=i + 1, state="unknown", expect_every=n.get("expect_every", 0)) for i, n in enumerate(nodes)]
        self.paths = [{"id": i + 1, "name": name, "order": [j + 1 for j in chain]} for i, (name, chain) in enumerate(paths)]
        self.patches = []
        fake = self

        class H(BaseHTTPRequestHandler):
            def log_message(self, *a):
                pass

            def send(self, body, code=200):
                b = json.dumps(body).encode()
                self.send_response(code)
                self.send_header("Content-Type", "application/json")
                self.send_header("Content-Length", str(len(b)))
                self.end_headers()
                self.wfile.write(b)

            def do_GET(self):
                if self.path == "/api/version":
                    return self.send("v0.10.0")
                if self.path == "/api/nodes":
                    return self.send(fake.nodes)
                if self.path == "/api/paths":
                    return self.send(fake.render_paths())
                self.send("not found", 404)

            def do_PATCH(self):
                m = re.fullmatch(r"/api/nodes/(\d+)/(up|degraded|down|unknown)", self.path)
                if not m:
                    return self.send("bad", 400)
                n = fake.nodes[int(m.group(1)) - 1]
                n["state"], n["last_reported_by"] = m.group(2), self.headers.get("X-Reported-By", "")
                fake.patches.append((n["id"], m.group(2)))
                self.send(n)

        self.server = ThreadingHTTPServer(("127.0.0.1", 0), H)
        self.url = f"http://127.0.0.1:{self.server.server_address[1]}"
        threading.Thread(target=self.server.serve_forever, daemon=True).start()

    def render_paths(self):
        out = []
        for p in self.paths:
            kids = [self.nodes[i - 1] for i in p["order"]]
            out.append({"id": p["id"], "name": p["name"], "state": rollup([k["state"] for k in kids]),
                        "edges": {"children": kids} if kids else {}})
        return out

    def close(self):
        self.server.shutdown()
        self.server.server_close()


# The board a careful adopter would build: the six servers under their
# asset tags, and each journey as DNS first, then its own server.
SERVERS = [{"name": n["name"], "config_id": n["config_id"], "expect_every": 300} for n in ESTATE["nodes"]]
INDEX = {n["id"]: i for i, n in enumerate(ESTATE["nodes"])}
GOOD_PATHS = [(p["name"], [INDEX["dns"]] + [INDEX[s] for s in p["spine"]]) for p in ESTATE["paths"]]


class Case(unittest.TestCase):
    def board(self, nodes, paths):
        fake = FakeSurfactor(nodes, paths)
        self.addCleanup(fake.close)
        return fake

    def score(self, fake, estate=ESTATE):
        return replay.replay(fake.url, estate, fake.url)

    def kinds(self, result):
        return sorted(f["kind"] for f in result["findings"])


class TestCorrectBoard(Case):
    def test_passes_every_window(self):
        r = self.score(self.board(SERVERS, GOOD_PATHS))
        self.assertTrue(r["passed"], r["findings"])
        self.assertEqual(set(r["counts"].values()), {0})
        self.assertEqual([w["window"] for w in r["windows"]], ["baseline"] + [t["id"] for t in ESTATE["truth"]])
        dns = next(w for w in r["windows"] if w["failed"] == ["dns"])
        self.assertTrue(all(p["board_state"] == "down" for p in dns["paths"]))
        self.assertTrue(all(m["by"] == "config_id" for m in r["node_map"]))
        self.assertTrue(all(p["substrate_first"] for p in r["path_map"]))

    def test_soft_degrade_keeps_every_path_green(self):
        r = self.score(self.board(SERVERS, GOOD_PATHS))
        soft = [w for w in r["windows"] if w["window"] != "baseline" and not w["failed"]]
        self.assertEqual(len(soft), 1)
        self.assertTrue(all(p["board_state"] == "up" and not p["impaired"] for p in soft[0]["paths"]))


class TestMissingDNS(Case):
    def test_path_without_dns_stays_green_when_dns_is_down(self):
        paths = [(n, c if n != "Booking page" else [INDEX["booking"]]) for n, c in GOOD_PATHS]
        r = self.score(self.board(SERVERS, paths))
        self.assertFalse(r["passed"])
        self.assertEqual(self.kinds(r), ["missed_red", "missing_dns_in_path"])
        missed = next(f for f in r["findings"] if f["kind"] == "missed_red")
        self.assertEqual((missed["path"], missed["board_state"]), ("booking", "up"))
        self.assertEqual(missed["window"], next(t["id"] for t in ESTATE["truth"] if t["failed"] == ["dns"]))

    def test_stage_paths_complete_unreached_without_dns(self):
        paths = [(n, c if n != "Email in" else [INDEX["mail-in"], INDEX["dc"]]) for n, c in GOOD_PATHS]
        fake = self.board(SERVERS, paths)
        st = stages.board_stages(fake.nodes, fake.render_paths(), ESTATE)
        self.assertFalse(st["paths_complete"]["reached"])
        self.assertIn("4 of 5", st["paths_complete"]["evidence"])
        self.assertIn("without the DNS server: Email in", st["paths_complete"]["evidence"])


class TestUnmapped(Case):
    def test_untagged_nodes_match_by_host_or_address_else_unmapped(self):
        nodes = copy.deepcopy(SERVERS)
        nodes[INDEX["radius"]] = {"name": "Wi-Fi auth", "target": "radius.lab.test:1812"}
        nodes[INDEX["mail-in"]] = {"name": "IMAP", "description": "Dovecot on 172.28.0.14, port 143"}
        nodes[INDEX["dc"]] = {"name": "Domain controller"}  # nothing to match on
        nodes.append({"name": "Router", "target": "172.28.0.1"})  # not 172.28.0.10..15
        r = self.score(self.board(nodes, GOOD_PATHS))
        by = {m["name"]: (m["system"], m["by"]) for m in r["node_map"]}
        self.assertEqual(by["Wi-Fi auth"], ("radius", "target"))
        self.assertEqual(by["IMAP"], ("mail-in", "description"))
        self.assertIsNone(by["Domain controller"][0])
        self.assertIsNone(by["Router"][0])
        self.assertEqual(self.kinds(r), ["unmapped_node", "unmatched_path"])
        self.assertEqual({f.get("system") or f.get("path") for f in r["findings"]}, {"dc", "domain-login"})

    def test_empty_board(self):
        r = self.score(self.board([], []))
        self.assertEqual(r["counts"]["unmapped_node"], 6)
        self.assertEqual(r["counts"]["unmatched_path"], 5)

    def test_one_path_for_everything_goes_red_for_the_wrong_journeys(self):
        r = self.score(self.board(SERVERS, [("Clinic", list(range(6)))]))
        self.assertGreater(r["counts"]["false_red"], 0)
        self.assertEqual(r["counts"]["missed_red"], 0)
        self.assertEqual(len({p["board_path"] for p in r["path_map"]}), 1)


class TestGuard(Case):
    def test_refuses_any_url_but_the_instance(self):
        fake = self.board(SERVERS, GOOD_PATHS)
        port = fake.server.server_address[1]
        for base, expected in [(fake.url, ""), (fake.url, f"http://127.0.0.1:{port + 1}"),
                               (f"http://localhost:{port}", f"http://localhost:{port}"),
                               ("http://10.0.0.5:8344", "http://10.0.0.5:8344")]:
            with self.assertRaises(replay.Refused):
                replay.replay(base, ESTATE, expected)
        self.assertEqual(fake.patches, [])

    def test_error_is_written_not_raised(self):
        with tempfile.TemporaryDirectory() as d:
            _, res = replay.run("http://127.0.0.1:1", os.path.join(HERE, "estate.json"), d, "")
            self.assertIn("PT_INSTANCE_URL", res["error"])
            self.assertIn("error", replay.report(os.path.join(d, "board-score.json")))
            self.assertIn("pt record", replay.report(os.path.join(d, "absent.json"))["error"])

    def test_report_lifts_the_result(self):
        with tempfile.TemporaryDirectory() as d:
            fake = self.board(SERVERS, GOOD_PATHS)
            path, _ = replay.run(fake.url, os.path.join(HERE, "estate.json"), d, fake.url)
            self.assertEqual(replay.report(path)["adopter"]["passed"], True)
            self.assertIsNone(replay.report(path)["world"])


class TestEstateSemantics(unittest.TestCase):
    def test_state_in_force_with_touching_windows_and_any_order(self):
        est = {"nodes": [{"id": "a"}, {"id": "b"}], "schedule": [
            {"t": "2026-11-02T02:00:00Z", "node": "a", "state": "up"},
            {"t": "2026-11-02T01:00:00Z", "node": "a", "state": "degraded"},
            {"t": "2026-11-02T00:30:00Z", "node": "a", "state": "down"},
        ]}
        # a's down window and degraded window touch: no return to up between
        self.assertEqual(replay.states_at(est, "2026-11-02T00:30:00Z"), {"a": "down", "b": "up"})
        self.assertEqual(replay.states_at(est, "2026-11-02T01:00:00Z")["a"], "degraded")
        self.assertEqual(replay.states_at(est, "2026-11-02T02:00:00Z")["a"], "up")

    def test_degraded_by_rule_is_not_red(self):
        est = copy.deepcopy(ESTATE)
        est["schedule"] = [{"t": "2026-11-02T05:00:00Z", "node": "booking", "state": "degraded"}]
        est["truth"] = [{"id": "inc-0001", "window_start": "2026-11-02T05:00:00Z", "window_end": "2026-11-02T06:00:00Z",
                         "failed": ["booking"], "paths_impaired": []}]
        fake = FakeSurfactor(SERVERS, GOOD_PATHS)
        try:
            r = replay.replay(fake.url, est, fake.url)
        finally:
            fake.close()
        self.assertTrue(r["passed"], r["findings"])
        booking = next(p for p in r["windows"][1]["paths"] if p["path"] == "booking")
        self.assertEqual(booking["board_state"], "degraded")

    def test_host_and_address_may_be_absent(self):
        systems = [{"id": "x", "config_id": "T-1"}, {"id": "y", "config_id": "T-2", "host": "y.test"}]
        self.assertEqual(replay.map_node({"name": "on y.test"}, systems), ("y", "name"))
        self.assertEqual(replay.map_node({"name": "x"}, systems)[0], None)

    def test_fixture_matches_the_asset_register(self):
        with open(os.path.join(HERE, "..", "..", "companies", "fernmarsh-vets", "documents", "assets.md")) as f:
            register = f.read()
        self.assertEqual(ESTATE["estate_version"], 1)
        self.assertEqual(len(ESTATE["nodes"]), 6)
        self.assertEqual(len(ESTATE["paths"]), 5)
        for n in ESTATE["nodes"]:
            row = next(l for l in register.splitlines() if l.startswith("| " + n["config_id"] + " |"))
            for field in ("host", "address"):
                if n.get(field):
                    self.assertIn(n[field], row)
        self.assertEqual(sorted(TAG.values()), [f"FMV-SRV-0{i}" for i in range(1, 7)])


class TestStages(Case):
    def test_correct_board_reaches_every_instance_stage(self):
        fake = self.board(SERVERS, GOOD_PATHS)
        st = stages.board_stages(fake.nodes, fake.render_paths(), ESTATE)
        for name in ("board_started", "node_created", "path_built", "assets_tagged", "paths_complete", "deadline_set"):
            self.assertTrue(st[name]["reached"], (name, st[name]))
        self.assertNotIn("reporter_reported", st)

    def test_assets_tagged_needs_every_tag(self):
        nodes = copy.deepcopy(SERVERS)
        nodes[0]["config_id"] = ""
        fake = self.board(nodes, [])
        st = stages.board_stages(fake.nodes, [], ESTATE)
        self.assertFalse(st["assets_tagged"]["reached"])
        self.assertIn(ESTATE["nodes"][0]["config_id"], st["assets_tagged"]["evidence"])


class TestSanitize(unittest.TestCase):
    def test_blanks_outward_urls_and_switches(self):
        with tempfile.TemporaryDirectory() as d:
            p = os.path.join(d, "surfactor.db")
            db = sqlite3.connect(p)
            db.execute("CREATE TABLE settings (id INTEGER PRIMARY KEY, key TEXT UNIQUE, value TEXT)")
            rows = {"status_webhook_url": "https://status.example.invalid/hook", "alert_webhook_url": "https://alerts.example.invalid/",
                    "self_heartbeat_url": "https://hc.example.invalid/ping", "self_heartbeat_on": "true",
                    "status_inbound_url": "https://in.example.invalid/", "suite_itapp_url": "http://itapp.invalid",
                    "suite_simplemeeting_url": "http://sm.invalid", "status_webhook_auto": "true", "wall_scale": "85",
                    "relay_target": "https://relay.example.invalid/x", "notes": "see hxxp later"}
            db.executemany("INSERT INTO settings (key, value) VALUES (?, ?)", rows.items())
            db.commit()
            db.close()
            changed = sanitize.sanitize(p)
            db = sqlite3.connect(p)
            got = dict(db.execute("SELECT key, value FROM settings"))
            db.close()
            for k in rows:
                if k.endswith("_url"):
                    self.assertEqual(got[k], "", k)
            self.assertEqual((got["self_heartbeat_on"], got["status_webhook_auto"], got["wall_scale"]), ("false", "false", "85"))
            self.assertNotIn("wall_scale", changed)
            self.assertEqual(got["relay_target"], "", "a URL under another name survived")
            self.assertEqual(got["notes"], "see hxxp later")

    def test_alert_channels_are_deleted(self):
        # v0.15.0's table: a bot token is not a URL, so nothing else would
        # find it.
        with tempfile.TemporaryDirectory() as d:
            p = os.path.join(d, "surfactor.db")
            db = sqlite3.connect(p)
            db.execute("CREATE TABLE channels (id INTEGER PRIMARY KEY, name TEXT, kind TEXT, secret TEXT)")
            db.execute("CREATE TABLE alert_states (id INTEGER PRIMARY KEY, channel_id INTEGER)")
            db.execute("INSERT INTO channels (name, kind, secret) VALUES ('ops', 'slack', 'not-a-url')")
            db.execute("INSERT INTO alert_states (channel_id) VALUES (1)")
            db.commit()
            db.close()
            self.assertEqual(sanitize.sanitize(p), ["channel ops"])
            db = sqlite3.connect(p)
            left = [db.execute(f"SELECT count(*) FROM {t}").fetchone()[0] for t in ("channels", "alert_states")]
            db.close()
            self.assertEqual(left, [0, 0])

    def test_board_without_settings_is_fine(self):
        with tempfile.TemporaryDirectory() as d:
            p = os.path.join(d, "surfactor.db")
            sqlite3.connect(p).close()
            self.assertEqual(sanitize.sanitize(p), [])


if __name__ == "__main__":
    unittest.main()
