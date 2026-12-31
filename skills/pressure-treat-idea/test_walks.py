import json
import os
import re
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

import walks

HERE = Path(__file__).parent


def walk(first=2, finished=True, **more):
    return {"tasks": [
        {"id": "1", "finished": finished, "note": "Fine.", "steps": [
            {"do": "Open <Returns>", "see": "A list", "new": True},
            {"do": "Drop a book in", "see": "A beep", "times": first}]},
        {"id": "2", "finished": True, "steps": [{"do": "Tap Undo", "see": "Back"}]},
    ], "trouble": [{"what": "The beep is the same either way"}], **more}


class Walks(unittest.TestCase):
    def setUp(self):
        d = tempfile.TemporaryDirectory()
        self.addCleanup(d.cleanup)
        self.dir = Path(d.name)
        self.idea = {
            "goal": "Bring books back & be sure of it",
            "jobs": [{"id": "1", "name": "Two books back"}, {"id": "2", "name": "Wrong book", "mistake": True}],
            "methods": [
                {"key": "A", "name": "A slot", "pick": True, "final": True,
                 "walks": [{"who": "New tester", "file": "a.json"}, {"who": "Returning tester", "file": "b.json"}]},
                {"key": "B", "name": "A desk", "walks": [{"who": "New tester", "file": "c.json"}]},
            ],
        }
        self.put("a.json", walk())
        self.put("b.json", walk())
        self.put("c.json", walk(first=1))

    def put(self, name, what):
        (self.dir / name).write_text(json.dumps(what), encoding="utf-8")

    def load(self):
        self.put("idea.json", self.idea)
        return walks.load(self.dir / "idea.json")

    def test_a_repeated_step_counts_each_time_and_a_mistake_is_not_in_the_total(self):
        idea = self.load()
        self.assertEqual(walks.total(idea, idea["methods"][0]["walks"][0]), 3)
        self.assertNotIn("differently", walks.count(idea))

    def test_testers_who_disagree_are_pointed_out(self):
        self.put("b.json", walk(first=5))
        self.assertIn("differently", walks.count(self.load()))

    def test_a_walk_that_stops_early_says_so_beside_its_number(self):
        self.put("c.json", walk(first=1, finished=False))
        idea = self.load()
        self.assertIn("1:2*", walks.count(idea))
        self.assertIn("2<small>not finished</small>", walks.table(idea))
        self.assertIn("Stops early: Two books back", walks.column(idea, idea["methods"][1]))

    def test_a_walk_that_does_not_say_whether_it_finished_is_refused(self):
        self.put("c.json", walk(finished=None))
        with self.assertRaisesRegex(walks.Bad, "c.json.*finished"):
            self.load()

    def test_a_second_tester_who_stopped_early_says_so_while_folded_away(self):
        self.put("b.json", walk(finished=False))
        idea = self.load()
        self.assertIn("Returning tester: 3 steps, stops early</summary>", walks.column(idea, idea["methods"][0]))
        self.put("b.json", walk())
        idea = self.load()
        self.assertIn("Returning tester: 3 steps</summary>", walks.column(idea, idea["methods"][0]))

    def test_two_jobs_with_one_id_are_refused(self):
        self.idea["jobs"].append({"id": "1", "name": "Another"})
        with self.assertRaisesRegex(walks.Bad, "same id"):
            self.load()

    def test_the_page_is_utf8_whatever_the_machine_uses(self):
        self.load()
        template = (HERE / "references/page.html").read_text(encoding="utf-8")
        (self.dir / "page.html").write_text(re.sub(r"TODO[^<\n]*", "words", template), encoding="utf-8")
        env = {**os.environ, "LC_ALL": "C", "PYTHONCOERCECLOCALE": "0", "PYTHONUTF8": "0"}
        env.pop("PYTHONIOENCODING", None)
        got = subprocess.run([sys.executable, HERE / "walks.py", "page", self.dir / "idea.json", self.dir / "page.html"], env=env, capture_output=True)
        self.assertEqual(got.returncode, 0, got.stderr)
        self.assertIn("What this can’t tell you", got.stdout.decode("utf-8"))

    def test_a_job_nobody_walked_is_refused(self):
        w = walk()
        w["tasks"].pop()
        self.put("c.json", w)
        with self.assertRaisesRegex(walks.Bad, "c.json"):
            self.load()

    def test_a_count_that_is_not_a_number_is_refused(self):
        for times in (0, "6", True):
            self.put("c.json", walk(first=times))
            with self.assertRaisesRegex(walks.Bad, "c.json.*times"):
                self.load()

    def test_the_page_is_refused_until_it_is_written(self):
        template = (HERE / "references/page.html").read_text(encoding="utf-8")
        with self.assertRaisesRegex(walks.Bad, "TODO the recommendation"):
            walks.page(self.load(), template)
        out = walks.page(self.load(), re.sub(r"TODO[^<\n]*", "words", template))
        self.assertNotIn("<!-- walks:", out)
        self.assertIn("Bring books back &amp; be sure of it", out)
        self.assertIn("Open &lt;Returns&gt;", out)
        self.assertIn("<b>2–3</b>", out)
        self.assertLess(out.index("A. A slot</h3>"), out.index("B. A desk</h3>"))


if __name__ == "__main__":
    unittest.main()
