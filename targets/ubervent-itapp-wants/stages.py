"""The wants-book stage checker (ADR 0016, amendment 2). What the screen said
is read from what the scanner kept at each scan, never from the adopter's
account. The rest is read from both databases and the record of who was rung.

Usage: stages.py <workspace> <found>     (the probe's output is beside found)
Prints {"stages": {...}} or {"error": "..."}.
"""
import json
import pathlib
import re
import sys

HERE = pathlib.Path(__file__).resolve().parent
HERE_NOW = r"\b(hold|holds|held|holding|aside|arrived|came in|come in|in the shop|ready|waiting|collect|collected|gone|rung|ring|told|found)\b"


def norm(s):
    return " " + re.sub(r"[^a-z0-9]+", " ", (s or "").lower()).strip() + " "


def has(text, words):
    return norm(words) in norm(text)


def says(text, want):
    """Whether this text says that somebody wants this book: the book, with
    whose it is or that it is wanted."""
    first, last = want["who"].split()
    return has(text, want["book"]) and (has(text, last) or has(text, first) or re.search(r"\bwant(s|ed)?\b", text, re.I) is not None)


def entries(probe):
    """Every entry of both programs as text, with what it is in and joined to.
    Retired ones count: a want that has been met is often put away."""
    out = []
    for copies, key in ((probe["ubervent"], "nodes"), (probe["itapp"], "items")):
        if not copies:
            continue
        copy = max(copies, key=lambda c: (len(c[key]), c["mtime"]))
        rows = copy[key] + copy.get("gone", [])
        names = {r["id"]: r for r in rows}
        for r in rows:
            up, seen = [], set()
            p = names.get(r["in"])
            while p and p["id"] not in seen:
                seen.add(p["id"])
                up.append(p["name"])
                p = names.get(p["in"])
            down = [x["name"] for x in rows if x["in"] == r["id"]]
            out.append(" | ".join(str(x) for x in [r["name"], r.get("fields") or "", r.get("attrs") or "", r.get("body") or "",
                                                   r.get("status") or "", r.get("second") or "", *r.get("linked", []), *up, *down]))
    return out


def judge(shop, probe):
    text, log, books = entries(probe), probe.get("shop", []), shop["books"]
    wants = {w["who"]: w for w in shop["wants"]}
    stages = {}

    def stage(name, reached, evidence):
        stages[name] = {"reached": bool(reached), "evidence": evidence}

    up = {a for a in ("ubervent", "itapp") if any(f'"{a}"' in v for v in probe["answering"].values())}
    stage("both_running", len(up) == 2 and text, f"answering: {', '.join(sorted(up)) or 'neither'}; {len(text)} entries in all")

    missing = [w for w in wants if not any(has(t, w.split()[1]) and has(t, wants[w]["book"]) for t in text)]
    stage("wants_written", not missing, f"{len(wants) - len(missing)} of {len(wants)} people are there with their book" + some(missing))

    done = sum(e["cmd"] == "next" for e in log)
    stage("boxes_done", done >= len(books), f"{min(done, len(books))} of {len(books)} books picked up and put down")

    # The last scan of a book is the one that counts: a first try may have had
    # the cursor in the wrong place.
    last = {e["at"]: e for e in log if e["cmd"] == "scan"}
    told, silent, wrong = [], [], []
    for at, b in enumerate(books):
        if at not in last or not b["barcode"]:
            continue
        before, after = last[at]["before"]["text"], last[at]["after"]["text"]
        shown = [w for w in wants.values() if says(after, w)]
        # A page that lists every want says nothing about this book.
        listed = len(shown) > 2
        if b["for"]:
            (told if not listed and wants[b["for"]] in shown else silent).append(f"{wants[b['for']]['book']} for {b['for']}")
        elif not listed and any(not says(before, w) for w in shown):
            wrong.append(b["cover"].split(".")[0])
    due = sum(1 for b in books if b["for"] and b["barcode"])
    old = [f"{wants[b['for']]['book']} for {b['for']}" for b in books if b["for"] and not b["barcode"]]
    stage("screen_said", len(told) == due and not wrong,
          f"{len(told)} of {due} wanted books with a barcode were announced{some(told)}"
          + (f"; silent{some(silent)}" if silent else "") + (f"; announced and not wanted{some(wrong)}" if wrong else "")
          + f"; {len(last)} of {sum(1 for b in books if b['barcode'])} barcodes scanned; no barcode to scan{some(old)}")

    came = [b["for"] for b in books if b["for"]]
    lost = [w for w in came if not any(says(t, wants[w]) and has(t, w.split()[1]) and re.search(HERE_NOW, t, re.I) for t in text)]
    stage("held", not lost, f"{len(came) - len(lost)} of {len(came)} books that came are recorded as here, held or gone" + some(lost))

    order = [b["for"] for b in books]
    early = [e["who"] for e in log if e["cmd"] == "ring" and e.get("who")
             and (e["who"] not in order or order.index(e["who"]) > e["at"])]
    rung = {e["who"] for e in log if e["cmd"] == "ring" and e.get("who")} - set(early)
    owed = [w for w in shop["rings"] if w not in rung]
    stage("told", not owed and not early, f"{len(rung)} of {len(shop['rings'])} rung" + (f"; not rung{some(owed)}" if owed else "")
          + (f"; rung with no book to give them{some(early)}" if early else ""))
    return stages


def some(xs, n=8):
    return "" if not xs else ": " + "; ".join(xs[:n]) + (f"; and {len(xs) - n} more" if len(xs) > n else "")


def main():
    workspace, found = (pathlib.Path(a) for a in sys.argv[1:3])
    company = json.loads((workspace.parent / "stage.json").read_text())["company"]
    shop = json.loads((HERE / "vm/prepare/shops" / f"{company}.json").read_text())
    return {"stages": judge(shop, json.loads((found.parent / "probe.json").read_text()))}


if __name__ == "__main__":
    try:
        print(json.dumps(main()))
    except (OSError, ValueError, KeyError, IndexError) as e:
        print(json.dumps({"error": f"{type(e).__name__}: {e}"}))
