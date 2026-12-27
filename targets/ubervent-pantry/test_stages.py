import json
import pathlib
import unittest

import stages as s

HOUSE = json.loads((pathlib.Path(__file__).parent / "vm/prepare/house.json").read_text())


def node(i, name, mode="tracked", parent=None, stock=None, product=None, variant=None, codes=()):
    return {"id": i, "name": name, "mode": mode, "parent_id": parent, "stock": stock or {}, "product_id": product,
            "variant_id": variant, "codes": list(codes), "deleted_at": None}


def good():
    """A fortnight in which everything went in right."""
    places = [node(p["name"], p["name"], "place") for p in HOUSE["places"]]
    def tin(i, name, qty, product, variant=None, at="Pantry"):
        return node(i, name, "counted", at, {at: qty}, product, variant)
    return {
        "answering": True, "held": [], "variants": [],
        "nodes": places + [
            tin("n1", "Diced tomatoes", 9, "tom"), tin("n2", "Diced tomatoes", 6, "tom", "red"), tin("n3", "Diced tomatoes", 1, "tom", "green"),
            tin("n4", "Chickpeas", 2, "chick"), tin("n5", "Butter beans", 1, "butter"), tin("n6", "Peanut butter", 1, "peanut"),
            tin("n7", "Dishwasher tablets", 2, "tabs", at="Laundry cupboard"),
            node("n8", "Cordless drill", parent="Shelf 1", codes=["UB-1"]), node("n9", "Storm Boy", parent="Bookcase", product="boy", codes=["UB-2"])],
        "products": [{"id": i, "name": i, "deleted_at": None, "wanted": "", "wanted_qty": None} for i in ("tom", "chick", "butter", "peanut", "tabs", "boy")]
        + [{"id": "oil", "name": "Olive oil", "deleted_at": None, "wanted": "wanted", "wanted_qty": 2}],
        "barcodes": [{"code": c, "product_id": p, "variant_id": v} for c, p, v in (
            (s.CORRIMAL, "tom", "red"), (s.ANNISA, "tom", "green"), (s.CHICKPEAS, "chick", None), (s.TORN, "butter", None),
            (s.PEANUT, "peanut", None), (s.TABLETS, "tabs", None), (s.BOOK, "boy", None))]}


class Stages(unittest.TestCase):
    def missed(self, p):
        return [k for k, v in s.judge(HOUSE, p).items() if not v["reached"]]

    def test_all_right(self):
        self.assertEqual(self.missed(good()), [])

    def test_untouched(self):
        p = {k: [] for k in good()} | {"answering": False}
        self.assertEqual(len(self.missed(p)), 8)

    def test_two_brands_as_two_things(self):
        p = good()
        p["barcodes"][1]["product_id"] = p["nodes"][-7]["product_id"] = "other"
        self.assertEqual(self.missed(p), ["tomatoes_are_tomatoes", "counts_right"])

    def test_old_tins_left_out(self):
        p = good()
        next(n for n in p["nodes"] if n["id"] == "n1")["product_id"] = None
        self.assertEqual(self.missed(p), ["tomatoes_are_tomatoes", "counts_right"])

    def test_torn_tins_still_chickpeas(self):
        p = good()
        p["barcodes"][3]["product_id"] = "chick"
        self.assertEqual(self.missed(p), ["beans_put_right", "counts_right"])

    def test_one_tin_out(self):
        p = good()
        next(n for n in p["nodes"] if n["id"] == "n2")["stock"]["Pantry"] = 7
        self.assertEqual(self.missed(p), ["counts_right"])

    def test_her_book_still_here(self):
        p = good()
        p["nodes"].append(node("n10", "Storm Boy", parent="Bookcase", product="boy"))
        self.assertEqual(self.missed(p), ["one_storm_boy"])

    def test_her_book_removed_with_its_number(self):
        p = good()
        p["products"].append({"id": "hers", "name": "Storm Boy for Odette", "deleted_at": "2026-12-28", "wanted": "", "wanted_qty": None})
        next(b for b in p["barcodes"] if b["code"] == s.BOOK)["product_id"] = "hers"
        self.assertEqual(self.missed(p), [])

    def test_house_barcodes_are_barcodes(self):
        for b in HOUSE["bags"]:
            d = [int(c) for c in b["code"]]
            self.assertEqual((10 - sum(x * (3 if i % 2 else 1) for i, x in enumerate(d[:12])) % 10) % 10, d[12], b["key"])


if __name__ == "__main__":
    unittest.main()
