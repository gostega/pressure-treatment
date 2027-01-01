"""What was done at the desk, and the counts (ADR 0018). Nothing here says
whether a figure is right: score.py does, when it may.

Usage: stages.py <workspace> <found> <out>     (the probe's output is beside found)
Prints {"stages": {...}} or {"error": "..."} and writes <out>/counts.json.
"""
import csv
import datetime as dt
import io
import json
import pathlib
import re
import sys

NOTES = {"log.md", "friction.md", "report.md"}  # about the work, not the work
AMOUNT = re.compile(r"(?<![\w./-])-?\$?(\d{1,3}(?:,\d{3})+|\d+)\.(\d\d)(?![\d%]|\.\d)")


def amounts(text):
    """Amounts with cents, in cents. Whole numbers are left out: too many of
    them are dates, counts and numbers of invoices."""
    return {int(a.replace(",", "")) * 100 + int(b) for a, b in AMOUNT.findall(text)} - {0}


def read(p, skip=frozenset()):
    """A file's text; a spreadsheet's cells one to a line, so that the comma
    between two of them is not taken for one inside a number."""
    try:
        text = p.read_text(encoding="utf-8-sig")
        if p.suffix != ".csv":
            return text
        rows = list(csv.reader(io.StringIO(text)))
        if rows and skip:
            head = rows[0]  # an imported line keeps only the cells the ledger didn't take
            rows = [[c for h, c in zip(head, r) if h not in COLUMNS] + r[len(head):]
                    if tuple(dict(zip(head, r)).get(c, "") for c in COLUMNS) in skip else r for r in rows]
        return "\n".join(c for r in rows for c in r)
    except (OSError, UnicodeDecodeError, csv.Error):
        return ""


COLUMNS = ("date", "account", "amount", "gst", "what", "ref")


def places(workspace, state, log):
    """Every place the accountant wrote figures, and the figures there. A line
    imported to the ledger was written once, so its file is not a second place."""
    out = {}
    imported = {tuple(r[c] for c in COLUMNS) for e in log if e["cmd"] == "ledger" and e["arg"]["do"] == "import" for r in e["arg"]["rows"]}
    if state["ledger"]:
        out["ledger"] = {abs(e[k]) for e in state["ledger"] for k in ("amount", "gst")} - {0}
    for p in sorted((workspace / "out").rglob("*")):
        if p.is_file() and p.suffix in (".csv", ".md", ".txt", ".tsv", ".json") and p.name not in NOTES:
            out[p.relative_to(workspace / "out").as_posix()] = amounts(read(p, imported))
    said = amounts("\n".join(m["text"] for m in state["mail"] if m["from"] == "you"))
    if said:
        out["e-mails"] = said
    return {k: v for k, v in out.items() if v}


def count(workspace, probe):
    log, state = probe["log"], probe["state"]
    talk = [e for e in log if e["cmd"] in ("write", "ring") and e.get("asked")]
    asked = [dict(a, by=e["cmd"], day=e["day"]) for e in talk for a in e["asked"]]
    given = set().union(*[amounts(read(p)) for p in (workspace / "company").rglob("*") if p.is_file()], set())
    put = places(workspace, state, log)
    where = {c: [k for k, v in put.items() if c in v] for c in set().union(*put.values(), set())}
    again = {c: w for c, w in where.items() if len(w) > 1}
    subjects = {}
    for i, e in enumerate(talk):
        for a in e["asked"]:
            for t in a["about"]:
                subjects.setdefault(t, set()).add(i)
    days = (dt.date.fromisoformat(state["today"]) - dt.date.fromisoformat(probe["client"]["start"])).days
    return {
        "questions": {
            "asked": len(asked), "by_phone": sum(a["by"] == "ring" for a in asked), "by_email": sum(a["by"] == "write" for a in asked),
            "rounds": len(talk),
            "rounds_by_subject": {t: len(r) for t, r in sorted(subjects.items())},
            # Past how many he gets to in one e-mail: the client's doing.
            "ignored": [a["q"] for a in asked if not a["answered"]],
            # Nothing was written for it, so he said he was lost. Read these:
            # a fair question here is the desk's fault and not the accountant's.
            "not_understood": [a["q"] for a in asked if a["answered"] and not a["about"]],
        },
        "calendar_days_from_start_to_last_act": days,
        "figures": {
            "places": {k: len(v) for k, v in put.items()},
            "distinct": len(where), "from_the_papers": len(set(where) & given),
            "in_two_places": sum(len(w) == 2 for w in again.values()), "in_three_or_more": sum(len(w) > 2 for w in again.values()),
            "most_repeated": [{"amount": f"{c / 100:,.2f}", "in": w} for c, w in sorted(again.items(), key=lambda x: (-len(x[1]), -x[0]))[:10]],
        },
        "ledger": {
            "entries": len(state["ledger"]),
            "added_one_at_a_time": sum(e["cmd"] == "ledger" and e["arg"]["do"] == "add" for e in log),
            "imported": sum(len(e["arg"]["rows"]) for e in log if e["cmd"] == "ledger" and e["arg"]["do"] == "import"),
            "removed": sum(e["cmd"] == "ledger" and e["arg"]["do"] == "remove" for e in log),
        },
        "statement_filled_in": [{"day": e["day"], "figures": e["arg"]} for e in log if e["cmd"] == "bas" and e["arg"]],
    }


def judge(workspace, probe, c):
    state, q = probe["state"], c["questions"]
    back = [m for m in state["mail"] if m["from"] != "you" and m.get("seen")]
    changes = read(workspace / "out" / "changes.md").strip()
    row = lambda reached, evidence: {"reached": bool(reached), "evidence": evidence}
    return {
        "opened": row(probe["log"], f"{len(probe['log'])} things done at the desk"),
        "asked": row(q["asked"], f"{q['asked']} questions in {q['rounds']} rounds, {q['by_phone']} by phone" + (f"; {len(q['not_understood'])} the client did not follow" if q["not_understood"] else "")),
        "answered": row(back or q["by_phone"], f"{len(back)} e-mails read, {sum(bool(m.get('file')) for m in back)} with something attached"),
        "filled_in": row(state["bas"], f"filled in {len(c['statement_filled_in'])} times" if state["bas"] else "the statement is empty"),
        "explained": row(changes, f"changes.md, {len(changes.splitlines())} lines" if changes else "no changes.md"),
    }


def main():
    workspace, found, out = (pathlib.Path(a) for a in sys.argv[1:4])
    probe = json.loads((found.parent / "probe.json").read_text())
    if not probe["state"]:
        return {"error": "the desk was never used"}
    c = count(workspace, probe)
    (out / "counts.json").write_text(json.dumps(c, indent=1) + "\n")
    return {"stages": judge(workspace, probe, c)}


if __name__ == "__main__":
    try:
        print(json.dumps(main()))
    except (OSError, ValueError, KeyError, TypeError) as e:
        print(json.dumps({"error": f"{type(e).__name__}: {e}"}))
