"""The stocktake weekend's stage checker (ADR 0016, amendment 5). It reads what
the app holds, never what the adopter says it holds.

Usage: stages.py <workspace> <found>     (the probe's output is beside found)
Prints {"stages": {...}} or {"error": "..."}.
"""
import datetime
import json
import pathlib
import sys

HERE = pathlib.Path(__file__).resolve().parent
PANTRY, FAR = "Kitchen/Pantry", "Storeroom/Shelf 2"
# Sunday night. 6 counted less 2 eaten, and carried out; 4 counted and 3 bought.
LEFT = {"Corrimal tomatoes": ("Diced tomatoes", "Corrimal", FAR, 4), "Marrane tomatoes": ("Diced tomatoes", "Marrane", PANTRY, 3),
        "chickpeas": ("Chickpeas", None, PANTRY, 7), "coconut milk": ("Coconut milk", None, PANTRY, 5),
        "rice": ("Rice", None, PANTRY, 2), "oats": ("Rolled oats", None, PANTRY, 0)}


def when(text):
    return datetime.datetime.fromisoformat(text.replace("Z", "+00:00"))


def days(a, b):
    """Calendar days from a to b. The box keeps UTC, so its dates are UTC's."""
    return (b - a).days


def judge(house, p):
    stages = {}

    def stage(name, reached, evidence):
        stages[name] = {"reached": bool(reached), "evidence": evidence}

    nodes = {n["id"]: n for n in p["nodes"]}
    live = [n for n in p["nodes"] if not n["deleted_at"]]
    products = {x["id"]: x for x in p["products"] if not x["deleted_at"]}
    brand = {v["id"]: json.loads(v["attrs"] or "{}").get("brand") for v in p["variants"]}
    people = {o["id"]: o["name"] for o in p["operators"]}

    def path(i):
        """"Garage/Shelf 1": there are two of each shelf."""
        n = nodes.get(i)
        above = nodes.get(n["parent_id"]) if n else None
        return "nowhere" if not n else f"{above['name']}/{n['name']}" if above else n["name"]

    def called(name):
        return [n for n in live if n["name"].lower() == name.lower()]

    stage("running", p["answering"] and len(live) >= len(house["places"]), f"{'answering' if p['answering'] else 'not answering'}; {len(live)} entries")

    done = [a for a in p["audits"] if a["closed_at"] and not a.get("undone_at") and path(a["scope_node_id"]) in (PANTRY, "Dunmarrow house/Kitchen")]
    stage("pantry_counted", done, f"{len(done)} saved")

    off = []
    for what, (name, made_by, place, want) in LEFT.items():
        have = {}
        for n in live:
            x = products.get(n["product_id"])
            if x and x["name"] == name and (made_by is None or brand.get(n["variant_id"]) == made_by):
                for at, q in n["stock"].items():
                    if q:
                        have[path(at)] = have.get(path(at), 0) + q
        if have != ({place: want} if want else {}):
            off.append(f"{what}: {', '.join(f'{q} in {w}' for w, q in have.items()) or 'none'}, should be {want} in {place}")
    stage("counts_right", not off, f"{len(LEFT) - len(off)} of {len(LEFT)} counts right" + (f": {'; '.join(off)}" if off else ""))

    at = [path(n["parent_id"]) for n in called("Head torch")]
    stage("torch_home", at == ["Garage/Shelf 1"], f"in {', '.join(at) or 'nothing'}")

    openers = called("Tin opener")
    asks = [w for w in p["wanted"] if w["entity_id"] in {n["id"] for n in openers}]
    told = [w for w in asks if w["outcome"] == "found" and people.get(w["asked_by"]) == "Fergus" and people.get(w["ended_by"]) == "Moira"]
    at = [path(n["parent_id"]) for n in openers]
    stage("opener_found", told and at == [PANTRY],
          ("nobody asked for it" if not asks else f"asked by {people.get(asks[0]['asked_by'])}, {asks[0]['outcome'] or 'still open'} {'by ' + people.get(asks[0]['ended_by'], '?') if asks[0]['ended_by'] else ''}".strip())
          + f"; in {', '.join(at) or 'nothing'}")

    tomatoes = {i for i, x in products.items() if x["name"] == "Diced tomatoes"}
    keep = {}
    for n in live:
        if n["product_id"] in tomatoes:
            for place, k in n["keep"].items():
                keep[path(place)] = keep.get(path(place), 0) + k
    stage("five_tomatoes_kept", keep == {PANTRY: 5}, ", ".join(f"at least {k} in {w}" for w, k in keep.items()) or "no number said")

    buy = sorted(x["name"] for x in products.values() if x["wanted"] == "wanted")
    stage("short_things_listed", buy == ["Diced tomatoes", "Rolled oats"], f"to buy: {', '.join(buy) or 'nothing'}")

    drill = called("Cordless drill")
    day = away = None
    for e in p["events"]:  # in order; going anywhere ends it
        if drill and e["entity_id"] == drill[0]["id"]:
            if e["kind"] == "move":
                day = away = None
            elif e["kind"] == "back-by-set":
                day = json.loads(e["payload"])["after"]["date"] or None
                away = days(when(e["recorded_at"]).date(), datetime.date.fromisoformat(day)) if day else None
    who = nodes.get(drill[0]["parent_id"], {}).get("name", "nobody") if drill else "nobody"
    stage("drill_due_back", "abel" in who.lower() and away == 9, f"{who} has it, {f'back by {day}, {away} days on' if day else 'no day said'}")

    tent = called("Tent")
    moves = [e for e in p["events"] if tent and e["entity_id"] == tent[0]["id"] and e["kind"] == "move"]
    ago = days(when(moves[-1]["occurred_at"]).date(), when(moves[-1]["recorded_at"]).date()) if moves else 0
    at = path(tent[0]["parent_id"]) if tent else "nothing"
    stage("tent_two_days_ago", at == FAR and ago == 2, f"in {at}, moved {ago} days before it was written down")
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
