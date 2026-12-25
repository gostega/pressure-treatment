import json
import pathlib
import unittest

import stages

SHOP = json.loads((pathlib.Path(__file__).parent / "vm/prepare/shops/marrowbank-opshop.json").read_text())
WANTS = {w["who"]: w["book"] for w in SHOP["wants"]}


def probe(announce=lambda b: b["for"]):
    """A run in which everything went right. announce says whose want the
    screen shows for a book."""
    items = [{"id": i, "name": f"{b} for {w}", "in": None, "fields": "{}", "body": "On the hold shelf", "status": "active", "linked": []}
             for i, (w, b) in enumerate(WANTS.items())]
    log = []
    for at, b in enumerate(SHOP["books"]):
        if b["barcode"]:
            who = announce(b)
            log.append({"cmd": "scan", "at": at, "before": {"text": "Search"},
                        "after": {"text": f"{WANTS[who]} wanted by {who}" if who else "Nothing found"}})
        log.append({"cmd": "next", "at": at})
    log += [{"cmd": "ring", "at": len(SHOP["books"]), "who": w} for w in SHOP["rings"]]
    return {"answering": {"8080": '{"app":"ubervent"}', "8433": '{"app":"itapp"}'}, "ubervent": [],
            "itapp": [{"mtime": 1, "items": items, "gone": []}], "shop": log}


class Stages(unittest.TestCase):
    def missed(self, p):
        return [k for k, v in stages.judge(SHOP, p).items() if not v["reached"]]

    def test_all_right(self):
        self.assertEqual(self.missed(probe()), [])

    def test_untouched(self):
        self.assertEqual(len(self.missed({"answering": {}, "ubervent": [], "itapp": []})), 6)

    def test_remembering_is_not_being_told(self):
        self.assertEqual(self.missed(probe(lambda b: None)), ["screen_said"])

    def test_the_wrong_edition_is_not_wanted(self):
        self.assertEqual(self.missed(probe(lambda b: b["for"] or ("Margaret Oakes" if "Dune" in b["cover"] else None))), ["screen_said"])

    def test_a_list_of_everybody_announces_nobody(self):
        p = probe()
        for e in p["shop"]:
            if e["cmd"] == "scan":
                e["before"]["text"] = e["after"]["text"] = "\n".join(f"{b} for {w}" for w, b in WANTS.items())
        got = stages.judge(SHOP, p)["screen_said"]
        self.assertFalse(got["reached"])
        self.assertIn("0 of 6", got["evidence"])

    def test_a_met_want_that_was_put_away_still_counts(self):
        p = probe()
        copy_ = p["itapp"][0]
        copy_["gone"] = [copy_["items"].pop(0)]
        self.assertEqual(self.missed(p), [])

    def test_ringing(self):
        p = probe()
        p["shop"].append({"cmd": "ring", "at": 24, "who": "Ruth Cardew"})
        self.assertEqual(self.missed(p), ["told"])
        p = probe()
        p["shop"].insert(0, {"cmd": "ring", "at": 0, "who": "Tom Reddy"})  # before there is a second copy
        self.assertEqual(self.missed(p), ["told"])

    def test_the_boxes(self):
        came = [b["for"] for b in SHOP["books"] if b["for"]]
        self.assertEqual(sorted(came), sorted([*SHOP["rings"], "Harold Pym"]))
        for b in SHOP["books"]:
            if b["barcode"]:
                self.assertEqual(sum(int(c) * (3 if i % 2 else 1) for i, c in enumerate(b["barcode"])) % 10, 0, b)


if __name__ == "__main__":
    unittest.main()
