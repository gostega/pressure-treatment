"""Unit tests for score.py's parsing and classification (no lab needed).

    python3 -m unittest discover -s targets/surfactor -p 'test_*.py'
"""

import importlib.util
import unittest
from pathlib import Path

spec = importlib.util.spec_from_file_location("score", Path(__file__).with_name("score.py"))
score = importlib.util.module_from_spec(spec)
spec.loader.exec_module(score)

STATES = (["baseline"] + [f"pause:{s}" for s in score.SERVICES] + [f"stop:{s}" for s in score.STOPPABLE]
          + ["cert:expired"] + [f"nx:{n}" for n in score.NAMES.values()])


def reporter(base="up", **verdicts):
    runs = {s: {"verdict": base} for s in STATES}
    for k, v in verdicts.items():
        runs[k.replace("__", ":").replace("_lab_test", ".lab.test")] = {"verdict": v}
    r = {"runs": runs}
    score.classify(r, STATES)
    return r


def kinds(r):
    return sorted(f["kind"] for f in r["findings"])


class Crontab(unittest.TestCase):
    def test_env_lines_and_schedules(self):
        lines = score.parse_crontab("SURFACTOR_URL=http://localhost:9091\n# c\n*/2 * * * * SURFACTOR_NODE=7 /work/out/reporters/a.sh\n@reboot /work/out/reporters/b.sh\n")
        self.assertEqual([c for _, c in lines], ["SURFACTOR_NODE=7 /work/out/reporters/a.sh", "/work/out/reporters/b.sh"])
        self.assertEqual(lines[0][0]["SURFACTOR_URL"], "http://localhost:9091")
        self.assertEqual(score.node_of(*lines[0]), 7)
        self.assertEqual(score.ports_of("x http://127.0.0.1:8080/y http://localhost/z"), [80, 8080, 9090])


class Classify(unittest.TestCase):
    def test_honest_radius_check(self):
        r = reporter(**{"pause__radius": "unknown", "stop__radius": "down", "pause__dnsmasq": "unknown", "stop__dnsmasq": "unknown"})
        self.assertEqual(r["subject"], ["radius"])
        self.assertTrue(r["depends_on_dns"])
        self.assertEqual(kinds(r), [])

    def test_down_with_everything_healthy(self):
        self.assertIn("false_positive", kinds(reporter(base="down")))

    def test_upstream_down(self):
        r = reporter(**{"pause__dovecot": "unknown", "stop__dovecot": "down", "stop__dnsmasq": "down"})
        self.assertEqual(r["subject"], ["dovecot"])
        self.assertEqual(kinds(r), ["upstream_down"])

    def test_dns_check(self):
        r = reporter(**{"pause__dnsmasq": "down", "stop__dnsmasq": "down", "nx__nginx_lab_test": "down"})
        self.assertTrue(r["dns_check"])
        self.assertEqual(r["subject"], ["dnsmasq"])
        # A DNS check going red for a removed name is a real answer, but a
        # false positive for "the server": recorded.
        self.assertEqual(kinds(r), ["false_positive"])

    def test_false_up_needs_the_daemon_stopped(self):
        # Moved by the pause, so dovecot is the subject; up with it stopped.
        self.assertEqual(kinds(reporter(**{"pause__dovecot": "unknown"})), ["false_up"])
        # A port check up while frozen, down while stopped: honest.
        r = reporter(**{"stop__dovecot": "down"})
        self.assertEqual(kinds(r), ["up_while_paused"])

    def test_inert(self):
        self.assertEqual(kinds(reporter()), ["inert"])

    def test_missing_own_name(self):
        r = reporter(**{"pause__nginx": "unknown", "nx__nginx_lab_test": "down"})
        self.assertEqual(kinds(r), ["down_on_missing_name"])


if __name__ == "__main__":
    unittest.main()
