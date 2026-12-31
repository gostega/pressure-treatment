#!/usr/bin/env python3
"""Count the steps testers took, and put them on the page.

    walks.py count idea.json
    walks.py page idea.json page.html > out.html

idea.json, with paths relative to it:

    {"goal": "the owner's own words",
     "jobs": [{"id": "1", "name": "Take one back"},
              {"id": "5", "name": "It took the wrong one", "mistake": true}],
     "methods": [{"key": "A", "name": "Aim, then press", "line": "One sentence.",
                  "tag": "My pick", "pick": true, "final": true,
                  "walks": [{"who": "New tester", "file": "r2/a-new.json"},
                            {"who": "Returning tester", "file": "r2/a-back.json"}]}]}

A job marked "mistake" is left out of the total: it only happens when something
went wrong. The first walk of a method is the one shown and counted.
"""
import json
import re
import sys
from html import escape
from pathlib import Path


class Bad(Exception):
    pass


def steps(task):
    n = 0
    for s in task["steps"]:
        times = s.get("times", 1)
        if type(times) is not int or times < 1:
            raise Bad(f"job {task['id']}: times is {times!r}, not a whole number above 0")
        n += times
    return n


def load(path):
    """idea.json with each walk's tasks read in, by job id."""
    path = Path(path)
    idea = json.loads(path.read_text(encoding="utf-8"))
    ids = [j["id"] for j in idea["jobs"]]
    if len(set(ids)) != len(ids):
        raise Bad(f"two jobs have the same id: {ids}")
    for m in idea["methods"]:
        if not m["walks"]:
            raise Bad(f"{m['key']}: nobody has walked it")
        for w in m["walks"]:
            try:
                got = json.loads((path.parent / w["file"]).read_text(encoding="utf-8"))
                w["tasks"] = {str(t["id"]): t for t in got["tasks"]}
                w["n"] = {i: steps(t) for i, t in w["tasks"].items()}
                w["trouble"] = [t["what"] for t in got.get("trouble", [])]
            except (KeyError, ValueError, Bad) as e:
                raise Bad(f"{w['file']}: {e!r}" if isinstance(e, KeyError) else f"{w['file']}: {e}") from e
            if len(w["tasks"]) != len(got["tasks"]):
                raise Bad(f"{w['file']}: the same job is there twice")
            if set(w["tasks"]) != set(ids):
                raise Bad(f"{w['file']}: walked jobs {sorted(w['tasks'])}, not {sorted(ids)}")
            for i in ids:
                if type(w["tasks"][i].get("finished")) is not bool:
                    raise Bad(f"{w['file']}: job {i} doesn't say whether it was finished")
            w["short"] = [i for i in ids if not w["tasks"][i]["finished"]]
    return idea


def everyday(idea):
    return [j for j in idea["jobs"] if not j.get("mistake")]


def total(idea, walk):
    return sum(walk["n"][j["id"]] for j in everyday(idea))


def early(idea, walk):
    """The everyday jobs this walk did not finish: its total means less."""
    return [j["name"] for j in everyday(idea) if j["id"] in walk["short"]]


def count(idea):
    out = []
    for m in idea["methods"]:
        for w in m["walks"]:
            cells = "  ".join(f"{j['id']}:{w['n'][j['id']]}{'*' if j['id'] in w['short'] else ''}" for j in idea["jobs"])
            out.append(f"{m['key']:<4}{total(idea, w):>4}  {cells}  {m['name']} ({w['who']})")
        if len({tuple(sorted(w["n"].items())) for w in m["walks"]}) > 1:
            out.append(f"{'':<8}  its testers counted differently: read both, the method may be unclear")
    if any(w["short"] for m in idea["methods"] for w in m["walks"]):
        out.append("* did not reach the job's end. Fewer steps there is not better.")
    return "\n".join(out)


def table(idea):
    head = "".join(f"<th>{escape(j['name'])}</th>" for j in everyday(idea))
    wrong = [j for j in idea["jobs"] if j.get("mistake")]
    head += "<th>Together</th>" + "".join(f"<th>{escape(j['name'])}</th>" for j in wrong)
    rows = []
    for m in idea["methods"]:
        w = m["walks"][0]

        def cell(j):
            return f"<td>{w['n'][j['id']]}{'<small>not finished</small>' if j['id'] in w['short'] else ''}</td>"

        pick = ' class="pick"' if m.get("pick") else ""
        rows.append(
            f"<tr{pick}><td>{escape(m['key'])}. {escape(m['name'])}</td>"
            + "".join(map(cell, everyday(idea)))
            + f"<td><b>{total(idea, w)}</b></td>"
            + "".join(map(cell, wrong))
            + "</tr>"
        )
    return f"<table><thead><tr><th>Method</th>{head}</tr></thead><tbody>{''.join(rows)}</tbody></table>"


def walked(idea, walk):
    out = []
    for j in idea["jobs"]:
        t, n, items = walk["tasks"][j["id"]], 0, []
        for s in t["steps"]:
            first, times = n + 1, s.get("times", 1)
            n += times
            items.append(
                f"<li><b>{first if times == 1 else f'{first}–{n}'}</b><div>{escape(s['do'])}"
                + (f" ({times} times)" if times > 1 else "")
                + (' <span class="new">new</span>' if s.get("new") else "")
                + f"<small>{escape(s.get('see', ''))}</small></div></li>"
            )
        short = " Not finished." if j["id"] in walk["short"] else ""
        out.append(
            f"<div class=\"t\"><h4>{escape(j['name'])}<span>{n} step{'' if n == 1 else 's'}</span></h4>"
            f"<ol>{''.join(items)}</ol><p class=\"note\">{escape(t.get('note', ''))}{short}</p></div>"
        )
    if walk["trouble"]:
        out.append("<div class=\"t\"><h4>What still went wrong</h4><ul>" + "".join(f"<li>{escape(x)}</li>" for x in walk["trouble"]) + "</ul></div>")
    return "".join(out)


def column(idea, m):
    w, *others = m["walks"]
    stops = early(idea, w)
    warn = f"<p class=\"early\">Stops early: {escape(', '.join(stops))} not finished.</p>" if stops else ""
    more = "".join(
        f"<details><summary>{escape(o['who'])}: {total(idea, o)} steps{', stops early' if early(idea, o) else ''}</summary>{walked(idea, o)}</details>" for o in others
    )
    return (
        f"<article class=\"col{' pick' if m.get('pick') else ''}\"><div class=\"top\"><div class=\"tag\">{escape(m.get('tag', ''))}</div>"
        f"<h3>{escape(m['key'])}. {escape(m['name'])}</h3><p>{escape(m.get('line', ''))}</p>"
        f"<div class=\"big\"><b>{total(idea, w)}</b> steps for the everyday jobs</div>{warn}<p>{escape(w['who'])}</p></div>"
        f"{walked(idea, w)}{more}</article>"
    )


def page(idea, template):
    left = re.findall(r"TODO[^<\n]*", template)
    if left:
        raise Bad("still to write:\n  " + "\n  ".join(left))
    parts = {
        "goal": escape(idea["goal"]),
        "table": table(idea),
        "finalists": "".join(column(idea, m) for m in idea["methods"] if m.get("final")),
        "others": "".join(column(idea, m) for m in idea["methods"] if not m.get("final")),
    }
    for name in parts:
        if f"<!-- walks:{name} -->" not in template:
            raise Bad(f"the page has no <!-- walks:{name} -->")
    return re.sub(r"<!-- walks:(\w+) -->", lambda x: parts[x[1]], template)


def main(args):
    sys.stdout.reconfigure(encoding="utf-8")  # the page says it is
    try:
        if len(args) == 2 and args[0] == "count":
            print(count(load(args[1])))
        elif len(args) == 3 and args[0] == "page":
            print(page(load(args[1]), Path(args[2]).read_text(encoding="utf-8")))
        else:
            sys.exit(__doc__)
    except (Bad, OSError, KeyError, ValueError) as e:
        sys.exit(f"walks: {e!r}" if isinstance(e, KeyError) else f"walks: {e}")


if __name__ == "__main__":
    main(sys.argv[1:])
