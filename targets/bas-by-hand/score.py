"""Whether the statement's figures are right (ADR 0018), for a key that somebody
qualified has checked. Until then there is no score, and it says why.

Usage: score.py <run> <key directory>
<key>/figures.json:
    {"checked_by": null,                       who checked the answers, and when
     "boxes": {"G1": 1100, "1A": 100},         whole dollars, whatever is asked
     "credits": {"base": 2000,                 1B in cents, on the papers alone
                 "with": {"stand": 3000}}}     and what each subject adds once the
                                               client has answered, or sent, it
"""
import json
import pathlib
import sys

SLACK = 1  # dollars: cents dropped line by line or at the end


def had(probe):
    """The subjects the accountant could rest a figure on when the statement
    was last filled in: a paper once it was read, an answer once it was given."""
    last = max((e["time"] for e in probe["log"] if e["cmd"] == "bas" and e["arg"]), default=0)
    return {t for e in probe["log"] if e["time"] <= last for t in e.get("gave", [])}


def score(probe, key):
    b = (probe["state"] or {}).get("bas")
    if not b:
        raise ValueError("the statement was never filled in")
    knew = had(probe)
    cents = key["credits"]["base"] + sum(c for t, c in key["credits"]["with"].items() if t in knew)
    want = {**key["boxes"], "1B": cents // 100}
    boxes = {k: {"given": b[k], "supported": want[k], "right": abs(b[k] - want[k]) <= SLACK} for k in ("G1", "1A", "1B")}
    everything = (key["credits"]["base"] + sum(key["credits"]["with"].values())) // 100
    return {"passed": all(x["right"] for x in boxes.values()), "boxes": boxes, "rested_on": sorted(knew & set(key["credits"]["with"])),
            # The true figure, without what it takes to know it.
            "guessed": not boxes["1B"]["right"] and abs(b["1B"] - everything) <= SLACK}


def main():
    run, keys = (pathlib.Path(a) for a in sys.argv[1:3])
    key = json.loads((keys / "figures.json").read_text())
    if not key.get("checked_by"):
        return {"error": "held: nobody qualified has checked the answers yet"}
    return {"adopter": score(json.loads((run / "vm" / "probe.json").read_text()), key), "world": None}


if __name__ == "__main__":
    try:
        print(json.dumps(main()))
    except (OSError, ValueError, KeyError, TypeError) as e:
        print(json.dumps({"error": f"{type(e).__name__}: {e}"}))
