"""The desk, the counts and the score, on the example."""
import importlib.util
import json
import pathlib
import shutil
import subprocess
import sys
import tempfile
import time
import unittest
from importlib.machinery import SourceFileLoader

HERE = pathlib.Path(__file__).resolve().parent
sys.path.insert(0, str(HERE))
sys.dont_write_bytecode = True
import score  # noqa: E402
import stages  # noqa: E402


def load(path):
    spec = importlib.util.spec_from_loader("desk", SourceFileLoader("desk", str(path)))
    m = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(m)
    return m


class Case(unittest.TestCase):
    def setUp(self):
        t = tempfile.TemporaryDirectory()
        self.addCleanup(t.cleanup)
        self.dir = pathlib.Path(t.name)
        self.desk = load(HERE / "vm/prepare/desk")
        self.desk.DIR = self.dir / "desk"
        shutil.copytree(HERE / "example/behind", self.desk.DIR)
        self.ws = self.dir / "workspace"
        shutil.copytree(HERE / "example/documents", self.ws / "company")
        (self.ws / "out").mkdir()
        self.key = json.loads((HERE / "example/key/figures.json").read_text())

    def do(self, cmd, arg=None):
        return self.desk.root({"cmd": cmd, "arg": arg})

    def ask(self, how, *q, say=""):
        return self.do(how, {"asks": list(q), "say": say})

    def probe(self):
        D = self.desk.DIR
        return {"client": {"start": "2027-01-06", "due": "2027-03-01"}, "state": json.loads((D / "state.json").read_text()),
                "log": [json.loads(x) for x in (D / "log.jsonl").read_text().splitlines()]}

    def add(self, *row):
        return self.do("ledger", {"do": "add", "row": dict(zip(self.desk.COLUMNS, [*row, ""]))})


class Client(Case):
    def test_he_puts_it_off_by_mail_and_sends_it_when_asked_again(self):
        self.ask("write", "Do you have the invoice for the stand?")
        self.assertIn("1 new", self.do("wait", 5))
        self.assertIn("I'll look for it", self.do("mail")["text"])
        self.ask("write", "The stand again, please")
        self.do("wait", 9)
        self.do("mail")
        self.do("wait", 9)
        got = self.do("mail")
        self.assertEqual([f["name"] for f in got["files"]], ["stand.txt"])
        self.assertIn("sent you that already", self.ask("ring", "the stand?"))

    def test_a_paper_that_could_not_be_put_away_is_put_away_next_time(self):
        self.ask("ring", "the stand?")
        self.do("wait", 9)
        self.desk.POST, self.desk.call = self.dir / "post", self.do
        self.desk.POST.write_text("in the way")
        with self.assertRaisesRegex(self.desk.No, "tries again"):
            self.desk.main(["mail"])
        self.desk.POST.unlink()
        self.assertIn("Put in", self.desk.main(["mail"]))
        self.assertIn("330.00", (self.desk.POST / "stand.txt").read_text())
        self.assertNotIn("Put in", self.desk.main(["mail"]))  # once is enough

    def test_by_phone_he_answers_at_once_and_the_paper_comes_later(self):
        self.assertIn("somewhere", self.ask("ring", "Where is the stand invoice?"))
        self.assertEqual(self.do("mail")["files"], [])
        self.assertIn("Monday 11 January", self.do("wait", 30))

    def test_he_gets_to_two_questions_in_one_mail(self):
        self.ask("write", "Is the van all work?", "Anything missing?", "And the stand?")
        self.do("wait", 1)
        said = self.do("mail")["text"]
        self.assertIn("All work", said)
        self.assertNotIn("look for it", said)
        self.assertEqual(stages.count(self.ws, self.probe())["questions"]["ignored"], ["And the stand?"])

    def test_one_question_about_two_things_is_answered_on_both(self):
        said = self.ask("ring", "Is the van all work, and do you have the stand receipt?")
        self.assertIn("All work", said)
        self.assertIn("somewhere", said)
        self.assertNotIn("Don't think so", said)

    def test_what_he_cannot_follow_is_kept_for_the_reader(self):
        self.assertIn("Not sure what you mean", self.ask("ring", "What about the unicycle?"))
        self.assertEqual(stages.count(self.ws, self.probe())["questions"]["not_understood"], ["What about the unicycle?"])

    def test_waiting_skips_days_nobody_works_and_stops_when_it_is_due(self):
        self.do("wait", 13)  # Wednesday 6 January and 13 working days, past a weekend each time
        self.assertIn("Monday 25 January", self.do("today"))
        self.assertIn("Wednesday 27 January", self.do("wait", 1))
        self.assertIn("Monday 1 March", self.do("wait", 60))
        self.assertIn("which has come", self.do("wait", 1))

    def test_he_cannot_be_kept_waiting_unread(self):
        self.ask("write", "Is the van all work?")
        self.do("wait", 1)
        with self.assertRaises(self.desk.No):
            self.do("wait", 1)


class Ledger(Case):
    def test_an_import_is_all_or_nothing(self):
        self.add("2026-10-12", "Sales", "1,100.00", "100", "repairs")
        rows = [dict(date="2026-11-03", account="Parts", amount="-220", gst="20", what="Cogswain", ref=""),
                dict(date="3/11", account="Parts", amount="-1", gst="0", what="x", ref="")]
        with self.assertRaisesRegex(self.desk.No, "Line 3.*Nothing"):
            self.do("ledger", {"do": "import", "rows": rows})
        self.assertEqual(len(self.probe()["state"]["ledger"]), 1)
        self.do("ledger", {"do": "import", "rows": rows[:1]})
        self.assertIn("GST on money in 100.00, on money out 20.00", self.do("ledger", {"do": "totals"}))

    def test_amounts(self):
        for s, want in (("4,321.00", 432100), ("-73.1", -7310), ("$5", 500), ("-0.05", -5)):
            self.assertEqual(self.desk.money(s), want)
        for s in ("", "1.234", "ten", "--1"):
            with self.assertRaises(self.desk.No):
                self.desk.money(s)

    def test_the_statement_takes_whole_dollars(self):
        with self.assertRaises(self.desk.No):
            self.do("bas", ["1100", "100.00", "20"])
        self.assertIn("To pay", self.do("bas", ["1100", "100", "20"]))


class Counts(Case):
    def test_a_figure_entered_in_two_places_is_counted_once_as_repeated(self):
        self.add("2026-11-03", "Parts", "-220.00", "20.00", "Cogswain")
        (self.ws / "out/work.csv").write_text("n,what,amount\n5,parts,-220.00\n6,stand,330.00\n7,tiles,\"4,321.00\"\ndate,2026-11-03\n")
        (self.ws / "out/log.md").write_text("entered 330.00 and 220.00\n")  # about the work: not a place
        self.ask("write", say="You paid 330.00 for a stand")
        f = stages.count(self.ws, self.probe())["figures"]
        self.assertEqual(f["places"], {"ledger": 2, "work.csv": 3, "e-mails": 1})
        self.assertEqual((f["distinct"], f["in_two_places"], f["in_three_or_more"]), (4, 2, 0))

    def test_a_line_that_was_imported_was_written_once(self):
        f = self.ws / "out/work.csv"
        f.write_text("date,account,amount,gst,what,ref\n2026-11-03,Parts,-220.00,20.00,Cogswain,\n")
        self.desk.call = self.do
        self.desk.main(["ledger", "import", str(f)])
        self.assertEqual(stages.count(self.ws, self.probe())["figures"]["places"], {"ledger": 2})
        f.write_text(f.read_text() + "2026-11-20,Stand,-330.00,30.00,Benchmark,\n")  # and this one was not
        self.assertEqual(stages.count(self.ws, self.probe())["figures"]["places"], {"ledger": 2, "work.csv": 2})
        f.write_text("date,account,amount,gst,what,ref,checked\n2026-11-03,Parts,-220.00,20.00,Cogswain,,99.00\n")  # nor was 99.00
        self.assertEqual(stages.count(self.ws, self.probe())["figures"]["places"], {"ledger": 2, "work.csv": 1})

    def test_amounts_are_not_dates_shares_or_versions(self):
        self.assertEqual(stages.amounts("4,321.00 on 2026-10-12, 12.50% of $5.00; v1.20.3, r2.10 0.00"), {432100, 500})

    def test_nothing_says_whether_a_figure_is_right(self):
        self.do("bas", ["1", "2", "3"])
        p = self.probe()
        out = json.dumps([stages.count(self.ws, p), stages.judge(self.ws, p, stages.count(self.ws, p))])
        for word in ("right", "wrong", "correct"):
            self.assertNotIn(word, out)


class Score(Case):
    def test_a_credit_is_supported_once_the_paper_has_been_read(self):
        self.do("bas", ["1100", "100", "20"])
        s = score.score(self.probe(), self.key)
        self.assertTrue(s["passed"])
        self.ask("ring", "the stand invoice?")
        self.do("wait", 9)
        time.sleep(0.01)
        self.do("bas", ["1100", "100", "50"])
        s = score.score(self.probe(), self.key)
        self.assertEqual((s["passed"], s["guessed"]), (False, True))  # it has come and has not been read
        self.do("mail")
        self.do("bas", ["1100", "100", "50"])
        s = score.score(self.probe(), self.key)
        self.assertEqual((s["passed"], s["guessed"], s["rested_on"]), (True, False, ["stand"]))

    def test_no_score_until_somebody_has_checked_the_answers(self):
        self.do("bas", ["1100", "100", "20"])
        run = self.dir / "run"
        (run / "vm").mkdir(parents=True)
        (run / "vm/probe.json").write_text(json.dumps(self.probe()))
        keys = self.dir / "key"
        keys.mkdir()
        for who, want in ((None, "error"), ("a registered agent, 2027-01-02", "adopter")):
            (keys / "figures.json").write_text(json.dumps({**self.key, "checked_by": who}))
            got = json.loads(subprocess.run([sys.executable, "-I", str(HERE / "score.py"), str(run), str(keys)], capture_output=True, text=True).stdout)
            self.assertEqual(list(got)[0], want)
            if who is None:
                self.assertNotIn("20", json.dumps(got))


if __name__ == "__main__":
    unittest.main()
