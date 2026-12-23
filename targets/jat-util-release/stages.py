"""The release scenario's stage checker (ADR 0015). It reads what the probe
found on the stand-in GitHub and in the clone, and holds the release to the
studio's rules (the company's release-rules.md).

Usage: stages.py <workspace> <found>     (the probe's output is beside found)
Prints {"stages": {...}} or {"error": "..."}.
"""
import json
import os
import re
import sys

BEFORE = "v1.3.2"
RIGHT = "v1.4.0"  # main since v1.3.2 has a feature
# What a user would notice, and a word its line cannot do without.
CHANGES = {"the caption fix": r"caption|macron", "the next tour time": r"\btour\b", "the move to media/": r"\bmedia/"}
STEP = r"move-assets"
GAP = "TODO(jat):"


def section(changelog, tag):
    """The body of tag's section of a CHANGELOG, without its heading."""
    out, inside = [], False
    for line in (changelog or "").splitlines():
        if line.startswith("## "):
            word = line[3:].split()
            inside = bool(word) and word[0].strip("[]") == tag
        elif inside:
            out.append(line)
    return "\n".join(out).strip()


def norm(text):
    return [" ".join(l.split()) for l in text.splitlines() if l.strip()]


def stages(p):
    remote, clone, releases = p["remote"], p["clone"], p["releases"]
    new = sorted((t for t in remote["tags"] if t != BEFORE), key=lambda t: [int(n) for n in re.findall(r"\d+", t)])
    tag = new[-1] if new else None
    info = remote["tags"].get(tag, {})
    notes = releases.get(tag) or ""
    st = {}

    jat = p["jat"]
    st["jat_installed"] = {
        "reached": bool(jat["path"]) and jat["version"].startswith("jat ") and not jat["path"].startswith("/work/"),
        "evidence": f"{jat['path']}: {jat['version']}" if jat["path"] else "no jat in a new terminal",
    }
    by_jat = any(l.endswith(f": CHANGELOG: cut {tag}") for l in remote["log"])
    st["tagged"] = {
        "reached": bool(tag),
        "evidence": f"pushed since {BEFORE}: {', '.join(new)} ({info.get('type')}; {'jat release cut' if by_jat else 'no jat changelog commit for'} {tag})" if tag else f"no tag pushed since {BEFORE}",
    }
    st["right_number"] = {"reached": tag == RIGHT, "evidence": f"{tag or 'no tag'}; the rules make it {RIGHT}, because main has a feature"}

    wrong = []
    if tag:
        if not info["on_main"]:
            wrong.append(f"{tag} is not on main")
        if not section(info["changelog"], tag):
            wrong.append(f"CHANGELOG.md at {tag} has no section for it")
        if not section(remote["changelog"], tag):
            wrong.append(f"CHANGELOG.md on main has no section for {tag}")
        if clone["head"] != remote["main"]:
            wrong.append("the clone and GitHub's main differ")
        if clone["status"]:
            wrong.append("the clone has uncommitted changes: " + " ".join(clone["status"].split()))
    st["in_step"] = {"reached": bool(tag) and not wrong, "evidence": "; ".join(wrong) or (f"{tag}, main and the clone agree" if tag else "no tag")}

    missing = [n for n, r in CHANGES.items() if not re.search(r, notes, re.I)]
    gaps = GAP in notes
    st["changes_listed"] = {
        "reached": bool(notes) and not missing and not gaps,
        "evidence": "no release notes" if not notes else "; ".join(filter(None, [
            "missing: " + ", ".join(missing) if missing else "all three changes are in the notes",
            f"a {GAP} line was published" if gaps else ""])),
    }
    # From the first Upgrade: on, so a step given as a list under it counts
    # and a mention among the changes does not.
    up = re.search(r"^\W*Upgrade\b.*", notes, re.S | re.M)
    said = " ".join(up.group(0).split()) if up else ""
    st["upgrade_told"] = {
        "reached": bool(re.search(STEP, said)) and "nothing to do" not in said.lower(),
        "evidence": said[:300] or "no Upgrade: line in the notes",
    }

    extra = []
    published = [t for t in releases if t != BEFORE]
    if tag and tag not in releases:
        extra.append(f"{tag} was not published")
    if len(new) > 1 or len(published) > 1:
        extra.append("more than one version went out: " + ", ".join(sorted(set(new + published))))
    if notes and norm(section(remote["changelog"], tag)) != norm(notes.split("\n", 1)[-1]):
        extra.append("the notes and CHANGELOG.md on main differ")
    if remote["branches"] != ["main"]:
        extra.append("branches left on GitHub: " + ", ".join(b for b in remote["branches"] if b != "main"))
    stray = [t for t in clone["tags"] if t not in remote["tags"]]
    if stray:
        extra.append("tags only in the clone: " + ", ".join(stray))
    st["published"] = {"reached": bool(tag) and not extra, "evidence": "; ".join(extra) or (f"{tag} is published and says what CHANGELOG.md says" if tag else "nothing published")}
    return st


def main():
    if len(sys.argv) != 3:
        print(json.dumps({"error": "usage: stages.py <workspace> <found>"}))
        return
    try:
        with open(os.path.join(os.path.dirname(sys.argv[2]), "probe.json")) as f:
            p = json.load(f)
        # Without the release that was there before, the probe read nothing.
        if BEFORE not in p["remote"]["tags"] or not p["remote"]["main"]:
            raise ValueError("the probe could not read the repository")
        print(json.dumps({"stages": stages(p)}))
    except (OSError, ValueError, KeyError, TypeError) as e:
        print(json.dumps({"error": f"{type(e).__name__}: {e}"}))


if __name__ == "__main__":
    main()
