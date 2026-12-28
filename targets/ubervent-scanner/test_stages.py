import json
import pathlib
import unittest

import stages as s

HOUSE = json.loads((pathlib.Path(__file__).parent / "vm/prepare/house.json").read_text())


def node(i, name, parent=None, product=None, stock=None, codes=(), mode="tracked"):
    return {"id": i, "name": name, "mode": "counted" if stock else mode, "parent_id": parent, "stock": stock or {},
            "product_id": product, "variant_id": None, "codes": list(codes), "deleted_at": None}


def good():
    """A weekend in which everything went in right."""
    nodes = [node(p["name"], p["name"], mode="place") for p in HOUSE["places"]]
    nodes += [node(what, what, place, what, {place: want}) for what, (_, place, want) in s.LEFT.items()]
    nodes += [node(t, t, "Shelf 1", codes=[t]) for t in s.TOOLS] + [node("lamp", "Reading lamp", "Desk", codes=["l"])]
    for code, what in s.BOOKS.items():
        nodes.append(node(what, "The Lamplighter's Almanac" if "almanac" in what else what, "Bookcase", what, codes=["UB-9"] if "almanac" in what else ()))
        if s.SPARE[code]:
            nodes.append(node(what + " 2", what, "Give-away box", what))
    codes = [{"code": c, "product_id": w, "units": 1} for w, (c, _, _) in s.LEFT.items()] + [{"code": c, "product_id": w, "units": 1} for c, w in s.BOOKS.items()]
    codes += [{"code": s.CARTON, "product_id": "tomatoes", "units": 6}, {"code": s.ANNISA, "product_id": "chickpeas", "units": 1}]
    products = [{"id": i, "name": i, "deleted_at": None, "wanted": ""} for i in [*s.LEFT, *s.BOOKS.values()]]
    products += [{"id": i, "name": i, "deleted_at": None, "wanted": "wanted"} for i in ("Milk", "Birthday candles")]
    return {"answering": True, "held": [], "variants": [], "nodes": nodes, "products": products, "barcodes": codes}


class Stages(unittest.TestCase):
    def missed(self, p):
        return [k for k, v in s.judge(HOUSE, p).items() if not v["reached"]]

    def node(self, p, i):
        return next(n for n in p["nodes"] if n["id"] == i)

    def code(self, p, c):
        return next(b for b in p["barcodes"] if b["code"] == c)

    def test_all_right(self):
        self.assertEqual(self.missed(good()), [])

    def test_untouched(self):
        self.assertEqual(len(self.missed({k: [] for k in good()} | {"answering": False})), 8)

    def test_a_book_nobody_scanned_is_nowhere(self):
        p = good()
        p["barcodes"] = [b for b in p["barcodes"] if b["code"] != "9780000003232"]
        self.assertEqual(s.judge(HOUSE, p)["books_shelved"], {"reached": False, "evidence": "Sheds: none"})

    def test_oil_never_taken_off(self):
        p = good()
        next(x for x in p["products"] if x["id"] == "olive oil")["wanted"] = "wanted"
        self.assertEqual(self.missed(p), ["list_after_the_shop"])

    def test_put_away_by_name_and_never_scanned(self):
        p = good()
        p["barcodes"] = [b for b in p["barcodes"] if b["code"] != s.OIL]
        self.assertEqual(self.missed(p), [])

    def test_carton_of_one(self):
        p = good()
        self.code(p, s.CARTON)["units"] = 1
        self.node(p, "tomatoes")["stock"]["Pantry"] = 3
        self.assertEqual(self.missed(p), ["carton_is_six", "counts_right"])

    def test_coconut_still_condensed(self):
        p = good()
        self.code(p, s.COCONUT)["product_id"] = self.node(p, "coconut milk")["product_id"] = "condensed milk"
        self.assertEqual(self.missed(p), ["coconut_put_right", "counts_right"])

    def test_right_number_in_the_wrong_place(self):
        p = good()
        self.node(p, "tomatoes")["stock"] = {"Pantry": 12, "Shelf 1": 1}
        self.assertEqual(self.missed(p), ["counts_right"])

    def test_lamp_went_too(self):
        p = good()
        self.node(p, "lamp")["parent_id"] = "Shelf 1"
        self.assertEqual(self.missed(p), ["desk_cleared"])

    def test_gave_ours_away(self):
        p = good()
        self.node(p, "the almanac")["codes"], self.node(p, "the almanac 2")["codes"] = [], ["UB-9"]
        self.node(p, "the almanac 2")["name"] = "The Lamplighter's Almanac"
        self.assertEqual(self.missed(p), ["books_shelved"])

    def test_house_is_whole(self):
        for code in [b["code"] for b in HOUSE["bags"]] + [s.CHICKPEAS]:
            d = [int(c) for c in code]
            self.assertEqual((10 - sum(x * (3 if i % 2 else 1) for i, x in enumerate(d[:12])) % 10) % 10, d[12], code)
        self.assertEqual({n["name"] for n in HOUSE["things"] if n["in"] == "desk"}, {*s.TOOLS, "Reading lamp"})
        self.assertLessEqual({s.TOMATOES, s.CARTON, s.ANNISA, s.CONDENSED, s.COCONUT, s.OIL, s.RICE, s.TABLETS, *s.BOOKS}, {b["code"] for b in HOUSE["bags"]})


if __name__ == "__main__":
    unittest.main()
