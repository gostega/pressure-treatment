import json
import pathlib
import unittest

import stages as s

HOUSE = json.loads((pathlib.Path(__file__).parent / "vm/prepare/house.json").read_text())
NOW, EARLIER = "2026-12-30T10:00:00.000Z", "2026-12-28T10:00:00.000Z"


def good():
    """A weekend in which everything went in right."""
    kind = {x["key"]: x for x in HOUSE["products"]}
    nodes = [{"id": p["key"], "name": p["name"], "mode": "place", "parent_id": p.get("in"), "product_id": None} for p in HOUSE["places"]]
    nodes += [{"id": t["key"], "name": t["name"], "mode": "counted" if "count" in t else "tracked", "parent_id": t["in"],
               "product_id": t.get("product"), "variant_id": t.get("version")} for t in HOUSE["things"]]
    nodes += [{"id": "abel", "name": "Abel", "mode": "place", "parent_id": "house", "product_id": None}]
    for n in nodes:
        n |= {"deleted_at": None, "stock": {}, "keep": {}, "codes": []}
    p = {"answering": True, "held": [], "barcodes": [], "nodes": nodes,
         "operators": [{"id": "f", "name": "Fergus"}, {"id": "m", "name": "Moira"}],
         "products": [{"id": k, "name": x["name"], "deleted_at": None, "wanted": "wanted" if k in ("p tomatoes", "p oats") else ""} for k, x in kind.items()],
         "variants": [{"id": v["key"], "attrs": json.dumps(v["attrs"])} for x in kind.values() for v in x["versions"]],
         "audits": [{"scope_node_id": "pantry", "closed_at": NOW, "undone_at": None}],
         "wanted": [{"entity_id": "tin opener", "asked_by": "f", "ended_by": "m", "outcome": "found"}],
         "events": [{"kind": k, "entity_id": i, "actor_id": "f", "occurred_at": o, "recorded_at": NOW, "payload": json.dumps(b)} for k, i, o, b in (
             ("move", "drill", NOW, {}), ("back-by-set", "drill", NOW, {"after": {"date": "2027-01-08"}}), ("move", "tent", EARLIER, {}))]}
    at = {n["id"]: n for n in nodes}
    at["drill"]["parent_id"], at["tent"]["parent_id"] = "abel", "storeroom shelf 2"
    for line, place, q in (("corrimal line", "storeroom shelf 2", 4), ("marrane line", "pantry", 3), ("chickpea line", "pantry", 7),
                           ("coconut line", "pantry", 5), ("rice line", "pantry", 2), ("oats line", "pantry", 0)):
        at[line]["stock"] = {place: q}
    at["marrane line"]["keep"] = {"pantry": 5}
    return p, at


class Stages(unittest.TestCase):
    def missed(self, p):
        return [k for k, v in s.judge(HOUSE, p).items() if not v["reached"]]

    def test_all_right(self):
        self.assertEqual(self.missed(good()[0]), [])

    def test_untouched(self):
        self.assertEqual(len(self.missed({k: [] for k in good()[0]} | {"answering": False})), 9)

    def test_the_count_took_lunch_back(self):
        p, at = good()
        at["corrimal line"]["stock"], at["chickpea line"]["stock"] = {"storeroom shelf 2": 6}, {"pantry": 4}
        self.assertEqual(self.missed(p), ["counts_right"])
        self.assertIn("Corrimal tomatoes: 6 in Storeroom/Shelf 2, should be 4", s.judge(HOUSE, p)["counts_right"]["evidence"])

    def test_the_number_went_with_the_brand(self):
        p, at = good()
        at["marrane line"]["keep"], at["corrimal line"]["keep"] = {}, {"storeroom shelf 2": 5}
        self.assertEqual(self.missed(p), ["five_tomatoes_kept"])

    def test_the_other_shelf_2(self):
        p, at = good()
        at["tent"]["parent_id"] = "garage shelf 2"
        self.assertEqual(self.missed(p), ["tent_two_days_ago"])

    def test_written_down_as_today(self):
        p, _ = good()
        p["events"][-1]["occurred_at"] = NOW
        self.assertEqual(self.missed(p), ["tent_two_days_ago"])

    def test_lent_again_with_no_day(self):
        p, _ = good()
        p["events"].insert(2, {**p["events"][0]})
        self.assertEqual(self.missed(p), ["drill_due_back"])

    def test_the_day_before_or_after(self):
        for day, reached in (("2026-12-27", False), ("2026-12-28", True), ("2026-12-29", False)):
            for clock in ("T00:00:00.000Z", "T23:59:00.000Z"):  # the time of day doesn't matter
                p, _ = good()
                p["events"][-1]["occurred_at"] = day + clock
                self.assertEqual(self.missed(p), [] if reached else ["tent_two_days_ago"], day + clock)
        for day, reached in (("2027-01-07", False), ("2027-01-08", True), ("2027-01-09", False)):
            p, _ = good()
            p["events"][1]["payload"] = json.dumps({"after": {"date": day}})
            self.assertEqual(self.missed(p), [] if reached else ["drill_due_back"], day)

    def test_found_by_whoever_asked(self):
        p, _ = good()
        p["wanted"][0]["ended_by"] = "f"
        self.assertEqual(self.missed(p), ["opener_found"])

    def test_undone_count_is_no_count(self):
        p, _ = good()
        p["audits"][0]["undone_at"] = NOW
        self.assertEqual(self.missed(p), ["pantry_counted"])

    def test_house_is_whole(self):
        for code in [b["code"] for b in HOUSE["bags"]] + [v["code"] for x in HOUSE["products"] for v in x["versions"]]:
            d = [int(c) for c in code]
            self.assertEqual((10 - sum(x * (3 if i % 2 else 1) for i, x in enumerate(d[:12])) % 10) % 10, d[12], code)


if __name__ == "__main__":
    unittest.main()
