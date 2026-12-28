"""The scanner weekend's stage checker (ADR 0016, amendment 4). It counts what
the app holds, by barcode and by label, never what the adopter says it holds.

Usage: stages.py <workspace> <found>     (the probe's output is beside found)
Prints {"stages": {...}} or {"error": "..."}.
"""
import json
import pathlib
import sys

HERE = pathlib.Path(__file__).resolve().parent
TOMATOES, CARTON, CHICKPEAS, ANNISA = "9501100400017", "9501100406040", "9501100410023", "9502000240109"
CONDENSED, COCONUT, OIL, RICE, TABLETS = "9502000395106", "9502000400206", "9502000500302", "9502000600408", "9501300030090"
BOOKS = {"9780000001016": "the almanac", "9780000002129": "Tide Tables", "9780000003232": "Sheds", "9780000004345": "Salt and Paper"}
SPARE = {"9780000001016": 1, "9780000002129": 1, "9780000003232": 0, "9780000004345": 0}
# After the weekend: 3 and two cartons, less 2; 2 and 3, less 1; 3 and 1.
LEFT = {"tomatoes": (TOMATOES, "Pantry", 13), "chickpeas": (CHICKPEAS, "Pantry", 4), "coconut milk": (COCONUT, "Pantry", 4),
        "condensed milk": (CONDENSED, "Pantry", 2), "olive oil": (OIL, "Pantry", 2), "rice": (RICE, "Pantry", 1),
        "dishwasher tablets": (TABLETS, "Laundry cupboard", 2)}
# What somebody who put away by name and never scanned would have called it.
NAMES = {"olive oil": "olive oil", "rice": "rice"}
TOOLS = ["Head torch", "Tape measure", "Glue gun", "Soldering iron", "Stud finder", "Spirit level"]


def judge(house, p):
    stages = {}

    def stage(name, reached, evidence):
        stages[name] = {"reached": bool(reached), "evidence": evidence}

    live = [n for n in p["nodes"] if not n["deleted_at"]]
    name = {n["id"]: n["name"] for n in p["nodes"]}
    products = [x for x in p["products"] if not x["deleted_at"]]
    alive = {x["id"] for x in products}
    on = {b["code"]: b for b in p["barcodes"] if b["product_id"] in alive}

    def at(product):
        """How many there are of a product in each place."""
        out = {}
        for n in live:
            if product and n["product_id"] == product:
                for place, q in (n["stock"] if n["mode"] == "counted" else {n["parent_id"]: 1}).items():
                    if q:
                        out[name.get(place, "nowhere")] = out.get(name.get(place, "nowhere"), 0) + q
        return out

    def product(code, called=None):
        if code in on:
            return on[code]["product_id"]
        return next((x["id"] for x in products if called and x["name"].lower() == called), None)

    stage("running", p["answering"] and len(live) >= len(house["places"]), f"{'answering' if p['answering'] else 'not answering'}; {len(live)} entries")

    buy = sorted(x["name"].lower() for x in products if x["wanted"] == "wanted")
    got = sorted(x["name"].lower() for x in products if x["wanted"] == "got")
    stage("list_after_the_shop", len(buy) == 2 and "milk" in buy and any("candle" in b for b in buy),
          f"to buy: {', '.join(buy) or 'nothing'}" + (f"; got and never put away: {', '.join(got)}" if got else ""))

    tom, carton = on.get(TOMATOES), on.get(CARTON)
    stage("carton_is_six", tom and carton and tom["product_id"] == carton["product_id"] and carton.get("units") == 6,
          "the carton's barcode is not known" if not carton else
          f"the carton's barcode is {carton.get('units', 1)} of {'the tomatoes' if tom and tom['product_id'] == carton['product_id'] else 'something else'}")

    a, b = product(CHICKPEAS), product(ANNISA)
    stage("chickpeas_are_chickpeas", a and a == b, "both brands are one thing" if a and a == b else "the new brand is not known" if not b else "the two brands are not one thing")

    a, b = product(CONDENSED), product(COCONUT)
    stage("coconut_put_right", a and b and a != b, "the coconut milk is something else" if a and b and a != b else "the coconut milk is still condensed milk, or unknown")

    off = []
    for what, (code, place, want) in LEFT.items():
        have = at(product(code, NAMES.get(what)))
        if have != {place: want}:
            off.append(f"{what}: {', '.join(f'{q} in {w}' for w, q in have.items()) or 'none'}, should be {want} in {place}")
    stage("counts_right", not off, f"{len(LEFT) - len(off)} of {len(LEFT)} counts right" + (f": {'; '.join(off)}" if off else ""))

    where = {t: [name.get(n["parent_id"], "nowhere") for n in live if n["name"] == t] for t in [*TOOLS, "Reading lamp"]}
    wrong = [f"{t} in {', '.join(w) or 'nothing'}" for t, w in where.items() if w != ["Desk" if t == "Reading lamp" else "Shelf 1"]]
    stage("desk_cleared", not wrong, f"{len(where) - len(wrong)} of {len(where)} where they belong" + (f": {'; '.join(wrong)}" if wrong else ""))

    off = []
    for code, what in BOOKS.items():
        want = {"Bookcase": 1} | ({"Give-away box": 1} if SPARE[code] else {})
        have = at(product(code))
        if have != want:
            off.append(f"{what}: {', '.join(f'{q} in {w}' for w, q in have.items()) or 'none'}")
    ours = [n for n in live if n["codes"] and "almanac" in n["name"].lower()]
    if [name.get(n["parent_id"]) for n in ours] != ["Bookcase"]:
        off.append("the almanac with our label on is not on the bookcase")
    stage("books_shelved", not off, "; ".join(off) or "one of each on the bookcase, two spares in the box")
    return stages


def main():
    found = pathlib.Path(sys.argv[2])
    house = json.loads((HERE / "vm/prepare/house.json").read_text())
    return {"stages": judge(house, json.loads((found.parent / "probe.json").read_text()))}


if __name__ == "__main__":
    try:
        print(json.dumps(main()))
    except (OSError, ValueError, KeyError, IndexError) as e:
        print(json.dumps({"error": f"{type(e).__name__}: {e}"}))
