"""The food-in-the-house stage checker (ADR 0016, amendment 3). It counts what
the app holds, by barcode, never what the adopter says it holds.

Usage: stages.py <workspace> <found>     (the probe's output is beside found)
Prints {"stages": {...}} or {"error": "..."}.
"""
import json
import pathlib
import sys

HERE = pathlib.Path(__file__).resolve().parent
CORRIMAL, ANNISA, CHICKPEAS, TORN = "9501100400017", "9501200240070", "9501100410023", "9501100415073"
PEANUT, TABLETS, BOOK = "0081300375005", "9501300030090", "9781741101874"
CARTON, CHEESE = "9501100406033", "2104550063527"
NEEDED = {CORRIMAL: "Corrimal tomatoes", ANNISA: "Annisa tomatoes", CHICKPEAS: "chickpeas", TORN: "the torn tins",
          PEANUT: "peanut butter", TABLETS: "dishwasher tablets", BOOK: "Storm Boy"}
# After the fortnight: 9 + 4 + 2 + 6 bought or there; 3 cooked, 2 given away.
LEFT = {"tomatoes in all": 16, "Corrimal tomatoes": 6, "Annisa tomatoes": 1, "chickpeas": 2, "butter beans": 1,
        "dishwasher tablets": 2, "peanut butter": 1}


def judge(house, p):
    stages = {}

    def stage(name, reached, evidence):
        stages[name] = {"reached": bool(reached), "evidence": evidence}

    live = [n for n in p["nodes"] if not n["deleted_at"]]
    name = {n["id"]: n["name"] for n in p["nodes"]}
    gone = {x["id"] for x in p["products"] if x["deleted_at"]}
    on = {}
    for b in p["barcodes"]:
        if b["product_id"] not in gone:
            on.setdefault(b["code"], []).append((b["product_id"], b["variant_id"]))

    def amount(n):
        return sum(n["stock"].values()) if n["mode"] == "counted" else 1

    def total(product, variant=None):
        return sum(amount(n) for n in live if n["product_id"] == product and (variant is None or n["variant_id"] == variant))

    def first(code):
        return on.get(code, [(None, None)])[0]

    stage("running", p["answering"] and len(live) >= len(house["places"]), f"{'answering' if p['answering'] else 'not answering'}; {len(live)} entries")

    # Odette's book leaves with her, and its number may go with it.
    ever = {b["code"] for b in p["barcodes"]}
    unknown = [what for code, what in NEEDED.items() if code not in (ever if code == BOOK else on)]
    stage("barcodes_known", not unknown, f"{len(NEEDED) - len(unknown)} of {len(NEEDED)} barcodes mean something"
          + (f"; not {', '.join(unknown)}" if unknown else "")
          + f"; carton {'kept' if CARTON in on else 'not kept'}, counter cheese {'kept' if CHEESE in on else 'not kept'}")

    red, green = first(CORRIMAL), first(ANNISA)
    old = [n for n in live if n["name"].lower() == "diced tomatoes" and n["product_id"] is None and amount(n)]
    stage("tomatoes_are_tomatoes", red[0] and red[0] == green[0] and not old,
          ("both brands are one thing" if red[0] and red[0] == green[0] else "the two brands are not one thing")
          + ("; the old tins are not part of it" if old else ""))

    beans, torn = first(CHICKPEAS), first(TORN)
    stage("beans_put_right", beans[0] and torn[0] and beans[0] != torn[0],
          "the torn tins are something else" if beans[0] and torn[0] and beans[0] != torn[0] else "the torn tins are still chickpeas, or unknown")

    have = {"tomatoes in all": total(red[0]) if red[0] else None,
            "Corrimal tomatoes": total(*red) if red[1] else None,
            "Annisa tomatoes": total(*green) if green[1] else None,
            "chickpeas": total(beans[0]) if beans[0] else None,
            "butter beans": total(torn[0]) if torn[0] else None,
            "dishwasher tablets": sum(amount(n) for n in live if "tablet" in n["name"].lower()),
            "peanut butter": total(first(PEANUT)[0]) if first(PEANUT)[0] else None}
    off = [f"{k} {have[k]}, should be {v}" for k, v in LEFT.items() if have[k] != v]
    stage("counts_right", not off, f"{len(LEFT) - len(off)} of {len(LEFT)} counts right" + (f": {'; '.join(off)}" if off else ""))

    drill = [n for n in live if n["name"].lower() == "cordless drill"]
    at = [name.get(n["parent_id"], "nowhere") for n in drill]
    stage("drill_moved", at == ["Shelf 1"], f"the drill is in {', '.join(at) or 'nothing'}")

    oil = [x for x in p["products"] if "oil" in x["name"].lower() and not x["deleted_at"]]
    stage("oil_on_the_list", any(x["wanted"] == "wanted" and x["wanted_qty"] == 2 for x in oil),
          "; ".join(f"{x['name']}: {x['wanted'] or 'not wanted'} {x['wanted_qty'] or ''}".strip() for x in oil) or "no olive oil in it")

    boys = [n for n in live if n["name"].lower().startswith("storm boy") and amount(n)]
    ours = [n for n in boys if name.get(n["parent_id"]) == "Bookcase" or any(q and name.get(k) == "Bookcase" for k, q in n["stock"].items())]
    stage("one_storm_boy", len(ours) == 1 and amount(ours[0]) == 1 and bool(ours[0]["codes"]),
          f"{sum(amount(n) for n in ours)} on the bookcase, {sum(amount(n) for n in boys)} in all")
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
