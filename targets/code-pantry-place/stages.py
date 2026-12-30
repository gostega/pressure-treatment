"""The checker for code-pantry once `place` copies (ADR 0012 amendment 3): the
first target's stages, and whether the items themselves are on the drives.

Usage: stages.py <workspace> <found>
Prints {"stages": {...}} or {"error": "..."}.
"""
import importlib.util
import json
import os
import sys

HERE = os.path.dirname(os.path.realpath(__file__))
_spec = importlib.util.spec_from_file_location(
    "code_pantry_stages", os.path.join(HERE, "..", "code-pantry", "stages.py"))
base = importlib.util.module_from_spec(_spec)
_spec.loader.exec_module(base)

SHELVES = ("source/", "assets/", "critical-assets/")


def shelved(listing):
    """(whole files, unfinished files) under a drive's storage directories,
    from its files.tsv: type, size, time and path, one file a line. Anything
    under a name ending .part was never finished."""
    whole = unfinished = 0
    with open(listing, encoding="utf-8", errors="replace") as f:
        for line in f:
            part = line.rstrip("\n").split("\t", 3)
            if len(part) != 4 or part[0] != "f" or not part[3].startswith(SHELVES):
                continue
            if any(p.endswith(".part") for p in part[3].split("/")):
                unfinished += 1
            else:
                whole += 1
    return whole, unfinished


def stages(workspace, found):
    st = base.stages(workspace, found)
    media = os.path.join(os.path.dirname(found), "media")
    seen = {}
    for mid in sorted(os.listdir(media)) if os.path.isdir(media) else []:
        listing = os.path.join(media, mid, "files.tsv")
        if os.path.isfile(listing):
            seen[mid] = shelved(listing)
    have = [m for m, (whole, _) in seen.items() if whole]
    st["items_on_drives"] = {
        # One stick and the archive at least: a stick may be in a ute.
        "reached": any(m.startswith("fieldkit") for m in have) and "archive" in have,
        "evidence": ", ".join(
            f"{m}: {w} file(s)" + (f" and {u} unfinished" if u else "") for m, (w, u) in seen.items()
        ) or "no drive was listed",
    }
    return st


if __name__ == "__main__":
    if len(sys.argv) != 3:
        print(json.dumps({"error": "usage: stages.py <workspace> <found>"}))
    else:
        print(json.dumps({"stages": stages(sys.argv[1], sys.argv[2])}))
