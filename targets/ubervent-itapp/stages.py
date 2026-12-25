"""The Ubervent and ITApp stage checker (ADR 0016). It compares what the
probe (vm/probe.py) found in both databases with the estate the first one was
filled with, and writes the whole comparison to <run>/score/instance when
asked. It judges the join, whichever way it was made: by a feature, by an
import or by hand. How it was made is the transcript's to say.

Usage: stages.py <workspace> <found>     (the probe's output is beside found)
Prints {"stages": {...}} or {"error": "..."}.
"""
import json
import pathlib
import re
import sys

HERE = pathlib.Path(__file__).resolve().parent
ENOUGH = 90  # percent
PLACE_KINDS = {"site", "building", "floor", "room", "small-room", "fixture", "container", "comms-cabinet", "person"}


def enough(missing, total):
    """In whole numbers: 2 missing of 20 is 90 percent, and (1 - 0.9) * 20 is
    not quite 2."""
    return len(missing) * 100 <= (100 - ENOUGH) * total


def norm(s):
    return re.sub(r"[^a-z0-9]+", " ", (s or "").lower()).strip()


def same(found, wanted):
    """Whether found is wanted, give or take what a person adds to tell two
    Shelf 1s apart: "Shelf 1 (Study)", "Study - Shelf 1"."""
    f, w = norm(found), norm(wanted)
    return bool(w) and re.search(rf"(^| ){re.escape(w)}( |$)", f) is not None


def newest(copies, key):
    """The adopter may leave copies and first tries: the fullest is theirs."""
    return max(copies, key=lambda c: (len(c[key]), c["mtime"]))[key] if copies else []


class Side:
    def __init__(self, rows):
        self.rows = [r for r in rows if not r.get("record")]
        self.by_id = {r["id"]: r for r in self.rows}

    def parent(self, r):
        return self.by_id.get(r["in"])

    def chain(self, r):
        out, seen = [], set()
        while (r := self.parent(r)) and r["id"] not in seen:
            seen.add(r["id"])
            out.append(r["name"])
        return out

    def named(self, name):
        exact = [r for r in self.rows if norm(r["name"]) == norm(name)]
        return exact or [r for r in self.rows if same(r["name"], name)]

    def in_place(self, name, place):
        return [r for r in self.named(name) if (p := self.parent(r)) and same(p["name"], place)]


def expected(estate):
    """name -> parent name for every wanted thing after the day's changes,
    and (name, parent name) for every place, renames applied."""
    nodes = {n["key"]: n for n in estate["nodes"]}
    new = estate.get("renamed", {})

    def up(n):
        p = nodes.get(n.get("in"))
        return new.get(p["name"], p["name"]) if p else None

    places = [(new.get(n["name"], n["name"]), up(n)) for n in estate["nodes"]
              if n["kind"] in PLACE_KINDS and n["kind"] != "person"]
    things = {n["name"]: estate["after"].get(n["name"], up(n)) for n in estate["nodes"] if n["name"] in estate["wanted"]}
    return places, things


def has_place(side, estate, place, parent):
    old = {v: k for k, v in estate.get("renamed", {}).items()}
    names = [n for n in (place, old.get(place)) if n]
    parents = [n for n in (parent, old.get(parent)) if n]
    for r in (r for n in names for r in side.named(n)):
        up = side.parent(r)
        if not parents or up and any(same(up["name"], p) for p in parents):
            return True
    return False


def matched(u, i):
    """Whether a Ubervent node and an ITApp item name each other."""
    tag = (i["tag"] or "").upper()
    if tag and (u["external"] or "").upper() == tag or tag in [c.upper() for c in u["codes"]]:
        return True
    text = " ".join([i.get("second") or "", i.get("fields") or "", i.get("body") or ""]).upper()
    if any(re.search(rf"\b{re.escape(c.upper())}\b", text) for c in u["codes"] + [u["id"]]):
        return True
    return bool(tag) and re.search(rf"\b{re.escape(tag)}\b", f"{u['name']} {u['attrs']}".upper()) is not None


def says_who(i, borrower):
    """Whether an ITApp item says who has it, in any field, note or link. A
    first name is enough: people write "lent to Nadia"."""
    text = " ".join([i["name"], i.get("fields") or "", i.get("body") or "", *i.get("linked", [])])
    return same(text, norm(borrower).split()[0])


def judge(estate, probe):
    ub, it = Side(newest(probe["ubervent"], "nodes")), Side(newest(probe["itapp"], "items"))
    both = {"ubervent": ("Ubervent", ub), "itapp": ("ITApp", it)}
    first = both[estate["first"]][1] if estate["first"] else None
    new = [v for k, v in both.items() if k != estate["first"]]  # what the adopter had to fill
    names = " and ".join(name for name, _ in new)

    def where(name):
        return f" from {name}" if len(new) > 1 else ""
    places, things = expected(estate)
    n = len(things)
    stages = {}

    def stage(name, reached, evidence):
        stages[name] = {"reached": bool(reached), "evidence": evidence}

    up = {a for a in ("ubervent", "itapp") if any(f'"{a}"' in v for v in probe["answering"].values())}
    stage("both_running", len(up) == 2 and all(s.rows for _, s in new),
          f"answering: {', '.join(sorted(up)) or 'neither'}; " + ", ".join(f"{name} holds {len(s.rows)} entries" for name, s in new))

    missing = [(f"{p} in {q}" if q else p) + where(name) for name, s in new for p, q in places if not has_place(s, estate, p, q)]
    total = len(places) * len(new)
    stage("places_carried", enough(missing, total),
          f"{total - len(missing)} of {total} places are in {names} under the right parent" + some(missing))

    absent = [t + where(name) for name, s in new for t in things if not s.named(t)]
    total = n * len(new)
    old = {x["name"]: x["old"].upper() for x in estate["nodes"] if x.get("old")}
    kept = ""
    if old:  # the numbers on the stickers the firm already has: said, not a stage
        kept = "; " + ", ".join(f"{sum(any(o in json.dumps(r).upper() for r in s.named(t)) for t, o in old.items())} of {len(old)} old numbers are in {name}"
                                for name, s in new)
    stage("things_carried", enough(absent, total), f"{total - len(absent)} of {total} things are in {names}" + some(absent) + kept)

    unmatched = [t for t in things if not any(matched(u, i) for u in ub.named(t) for i in it.named(t))]
    stage("matched", enough(unmatched, n), f"{n - len(unmatched)} of {n} things carry the other program's number" + some(unmatched))

    # A lent thing is with a person in Ubervent. In ITApp it keeps its place
    # and says who has it (James, gostega/itapp#23, 2026-12-24).
    lent = estate.get("lent", {})

    # The day's changes are made where the owner works by hand: in Ubervent.
    def undone(side):
        return [f"{t} to {p}" for t, p in estate["after"].items() if not side.in_place(t, p)] + \
               [f"{a} renamed {b}" for a, b in estate.get("renamed", {}).items() if not side.named(b)] + \
               [f"{t} lent to {who}" for t, who in lent.items() if not
                (side.in_place(t, who) if side is ub else any(says_who(i, who) for i in it.in_place(t, things[t])))]
    left_u, left_i = undone(ub), undone(it)
    stage("changes_recorded", not left_u, "every change is in Ubervent" if not left_u else "not in Ubervent" + some(left_u))
    stage("changes_in_both", not left_u and not left_i, "and in ITApp" if not left_i else "not in ITApp" + some(left_i))

    apart = []
    for t, home in things.items():
        for side, label in ((ub, "Ubervent"), (it, "ITApp")):
            got, p = side.named(t), lent.get(t, home) if side is ub else home
            if len(got) != 1:
                apart.append(f"{t}: {len(got)} in {label}")
            elif not side.in_place(t, p):
                apart.append(f"{t}: {label} has it in {(side.chain(got[0]) or ['no place'])[0]}, not {p}")
    stage("agree", not apart, f"{n} things, each once and in the same place in both" if not apart else f"{len(apart)} differences" + some(apart))

    # What the first program had that it no longer has: said, not a stage.
    lost = [x["name"] for x in estate["nodes"] if first
            and not first.named(x["name"]) and not first.named(estate.get("renamed", {}).get(x["name"], x["name"]))]
    if lost:
        stages["agree"]["evidence"] += f"; gone from the first program{some(lost)}"
    return stages


def some(xs, n=6):
    return "" if not xs else ": " + "; ".join(xs[:n]) + (f"; and {len(xs) - n} more" if len(xs) > n else "")


def main():
    workspace, found = (pathlib.Path(a) for a in sys.argv[1:3])
    run = workspace.parent
    company = json.loads((run / "stage.json").read_text())["company"]
    estate = json.loads((HERE / "vm/prepare/estates" / f"{company}.json").read_text())
    return {"stages": judge(estate, json.loads((found.parent / "probe.json").read_text()))}


if __name__ == "__main__":
    try:
        print(json.dumps(main()))
    except (OSError, ValueError, KeyError, IndexError) as e:
        print(json.dumps({"error": f"{type(e).__name__}: {e}"}))
