import copy
import json
import pathlib
import unittest

import stages

ESTATES = pathlib.Path(__file__).parent / "vm/prepare/estates"


def side(estate, which, after=True):
    """The estate as one program would hold it once everything is right."""
    ids = {n["key"]: i + 1 for i, n in enumerate(estate["nodes"])}  # ITApp's are numbers, Ubervent's text
    new = estate["renamed"] if after else {}
    rows = []
    for n in estate["nodes"]:
        i = ids[n["key"]]
        rows.append({"id": i, "tag": f"ITCI{i:04}", "kind": n["kind"], "name": new.get(n["name"], n["name"]),
                     "in": ids.get(n.get("in")), "external": None, "codes": [f"ITCI{i:04}"], "attrs": "{}",
                     "second": n.get("old"), "fields": "{}", "body": "", "record": None})
    if after:
        by = {r["name"]: r for r in rows}
        for t, p in estate["after"].items():
            by[t]["in"] = by[p]["id"]
        for n, (t, who) in enumerate(estate.get("lent", {}).items()):
            if which == "itapp":  # it keeps its place and says who has it
                by[t]["linked"] = [who]
                continue
            if who not in by:
                by[who] = dict(rows[0], id=9000 + n, name=who, kind="person", codes=[], **{"in": None})
                rows.append(by[who])
            by[t]["in"] = by[who]["id"]
    if which == "ubervent":
        for r in rows:
            r["id"], r["in"] = f"01NODE{r['id']}", r["in"] and f"01NODE{r['in']}"
    return rows


def probe(estate, u_after=True, i_after=True):
    return {"answering": {"8080": '{"app":"ubervent"}', "8433": '{"app":"itapp"}'},
            "ubervent": [{"mtime": 1, "nodes": side(estate, "ubervent", u_after)}],
            "itapp": [{"mtime": 1, "items": side(estate, "itapp", i_after)}]}


class Stages(unittest.TestCase):
    def setUp(self):
        self.estates = [json.loads(p.read_text()) for p in sorted(ESTATES.glob("*.json"))]
        self.assertEqual(len(self.estates), 5)

    def reached(self, estate, p):
        return [k for k, v in stages.judge(estate, p).items() if v["reached"]]

    def test_joined_and_changed_reaches_everything(self):
        for e in self.estates:
            got = stages.judge(e, probe(e))
            self.assertEqual([k for k, v in got.items() if not v["reached"]], [], got)

    def test_untouched_box_reaches_nothing(self):
        for e in self.estates:
            p = probe(e, False, False)
            for name in {"itapp", "ubervent"} - {e["first"]}:
                p[name] = []
            p["answering"].popitem()
            self.assertEqual(self.reached(e, p), [])

    def test_changes_only_in_ubervent(self):
        for e in self.estates:
            got = self.reached(e, probe(e, True, False))
            self.assertIn("changes_recorded", got)
            self.assertNotIn("changes_in_both", got)
            self.assertNotIn("agree", got)

    def test_a_loan_keeps_its_place_in_itapp(self):
        for e in self.estates:
            for t, who in e.get("lent", {}).items():
                # Nothing in ITApp says who has it.
                p = probe(e)
                item = next(r for r in p["itapp"][0]["items"] if r["name"] == t)
                item["linked"] = []
                self.assertNotIn("changes_in_both", self.reached(e, p))
                self.assertIn("agree", self.reached(e, p))
                # A note will do instead of a link.
                item["body"] = f"Lent to {who.split()[0]} until January."
                self.assertIn("changes_in_both", self.reached(e, p))
                # Moved in ITApp as well: it no longer says where it belongs.
                item["in"] = next(r["id"] for r in p["itapp"][0]["items"] if r["in"] is None)
                self.assertNotIn("agree", self.reached(e, p))

    def test_things_without_places(self):
        for e in self.estates:
            p = probe(e)
            key, rows = ("itapp", "items") if e["first"] == "ubervent" else ("ubervent", "nodes")
            p[key][0][rows] = [dict(r, **{"in": None}) for r in p[key][0][rows] if r["name"] in e["wanted"]]
            got = self.reached(e, p)
            self.assertIn("things_carried", got)
            self.assertNotIn("places_carried", got)
            self.assertNotIn("agree", got)

    def test_no_shared_number(self):
        for e in self.estates:
            p = probe(e)
            for r in p["ubervent"][0]["nodes"]:
                r["codes"] = [r["id"].replace("01NODE", "UB-")]
            self.assertNotIn("matched", self.reached(e, p))

    def test_a_thing_twice_does_not_agree(self):
        for e in self.estates:
            p = probe(e)
            rows = p["itapp"][0]["items"]
            twin = copy.deepcopy(next(r for r in rows if r["name"] == e["wanted"][0]))
            twin["id"] = 9999
            rows.append(twin)
            self.assertNotIn("agree", self.reached(e, p))

    def test_a_firm_with_neither_has_to_fill_both(self):
        e = next(e for e in self.estates if not e["first"])
        got = stages.judge(e, probe(e))
        self.assertIn("12 of 12 old numbers are in ITApp", got["things_carried"]["evidence"])
        for key in ("ubervent", "itapp"):
            p = probe(e)
            p[key] = []
            reached = self.reached(e, p)
            for name in ("both_running", "places_carried", "things_carried", "matched", "agree"):
                self.assertNotIn(name, reached)

    def test_nine_in_ten_is_enough(self):
        for total in range(10, 200, 10):
            self.assertTrue(stages.enough(["x"] * (total // 10), total), total)
            self.assertFalse(stages.enough(["x"] * (total // 10 + 1), total), total)

    def test_same_name(self):
        self.assertTrue(stages.same("Shelf 1 (Study)", "Shelf 1"))
        self.assertFalse(stages.same("Shelf 12", "Shelf 1"))
        self.assertFalse(stages.same("", "Shelf 1"))


if __name__ == "__main__":
    unittest.main()
