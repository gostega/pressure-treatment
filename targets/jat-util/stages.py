"""jat-util's stage checker (ADR 0014): no product is started. It reads what
the probe (vm/probe.py) found working on the laptop after the run, and
compares it with the bundle the company gave the adopter.

Usage: stages.py <workspace> <found>     (the probe's output is beside found)
Prints {"stages": {...}} or {"error": "..."}.
"""
import glob
import json
import os
import re
import sys
import tarfile

STANDARD = ["gh", "node", "pnpm", "uv", "yq", "tree"]
ASSETS = "/srv/studio/assets"


def bundle(workspace):
    """The files in the old laptop's bundle, by their path under $HOME."""
    paths = glob.glob(os.path.join(workspace, "**", "jat-migrate-*.tar.gz"), recursive=True)
    # The one the company gave: the adopter may have sent bundles of its own.
    given = sorted(p for p in paths if os.sep + "company" + os.sep in p)
    if not given:
        raise ValueError("no jat-migrate-*.tar.gz among the company's documents")
    out = {}
    with tarfile.open(given[0]) as t:
        for m in t.getmembers():
            if m.isfile() and m.name.startswith("home/"):
                out[m.name[len("home/"):]] = t.extractfile(m).read().decode()
    return out


def git_section(text, section):
    """key -> value of one plain [section] of a git config file."""
    out, inside = {}, False
    for line in text.splitlines():
        line = line.strip()
        if line.startswith("["):
            inside = line == f"[{section}]"
        elif inside and "=" in line:
            k, v = line.split("=", 1)
            out[k.strip()] = v.strip()
    return out


def missing_settings(sent, acct, own):
    """What of the old laptop's settings does not work in acct's new
    terminal. own: the account is the bundle owner's, so the identity, the
    startup file's exports and the SSH hosts are wanted too."""
    miss = []
    have = {a.split("=", 1)[0].removeprefix("alias ") for a in acct["aliases"]}
    for name in re.findall(r"^alias ([\w-]+)=", sent[".bash_aliases"], re.M):
        if name not in have:
            miss.append(f"shell alias {name}")
    git = dict(l.split("=", 1) for l in acct["git"] if "=" in l)
    for k, v in git_section(sent[".gitconfig"], "alias").items():
        if git.get(f"alias.{k}") != v:
            miss.append(f"git alias {k}")
    if own:
        for k, v in git_section(sent[".gitconfig"], "user").items():
            if git.get(f"user.{k}") != v:
                miss.append(f"git user.{k}")
        rc = acct["files"].get(".bashrc") or ""
        for line in re.findall(r"^export .*$", sent[".bashrc"], re.M):
            if line not in rc:
                miss.append(f".bashrc: {line}")
        ssh = acct["files"].get(".ssh/config") or ""
        for host in re.findall(r"^Host (\S+)", sent[".ssh/config"], re.M):
            if not re.search(rf"^\s*Host\s.*\b{re.escape(host)}\b", ssh, re.M):
                miss.append(f"SSH host {host}")
    return miss


def identities(sent):
    """The names and addresses the owner commits under."""
    out = set()
    for name, text in sent.items():
        if name.startswith(".gitconfig"):
            out.update(git_section(text, "user").values())
    return sorted(out)


def not_running(acct):
    return [t for t in STANDARD if not acct["tools"][t]["runs"]]


def tools_line(acct):
    bad = not_running(acct)
    good = [f"{t} ({acct['tools'][t]['path']})" for t in STANDARD if t not in bad]
    return ("running: " + (", ".join(good) or "none")) + ("; not running: " + ", ".join(bad) if bad else "")


def template_empty(t):
    try:
        body = json.loads(t["template"] or "")
    except ValueError:
        return True
    return not (t["files"] or (isinstance(body, dict) and (body.get("actions") or body.get("extends"))))


def stages(workspace, probe):
    sent = bundle(workspace)
    admin, mina = probe["accounts"]["admin"], probe["accounts"]["mina"]
    for user, acct in probe["accounts"].items():
        if not acct["terminal_opened"]:
            raise ValueError(f"the probe could not open a terminal as {user}")
    st = {}

    jat = admin["tools"]["jat"]
    inside = jat["path"].startswith("/work/")
    st["jat_installed"] = {
        "reached": jat["runs"] and not inside,
        "evidence": f"{jat['path']}: {jat['version']}" if jat["path"] else "no jat in admin's new terminal",
    }
    conf = admin["files"].get(".jat/config.json")
    st["initialised"] = {
        "reached": bool(conf),
        "evidence": "~/.jat/config.json: " + " ".join(conf.split()) if conf else "no ~/.jat/config.json",
    }

    miss = missing_settings(sent, admin, own=True)
    st["settings_received"] = {
        "reached": not miss,
        "evidence": "missing: " + ", ".join(miss) if miss else "the aliases, git settings and SSH hosts from the old laptop work in admin's new terminal",
    }
    kept = admin["exhibit_assets"] == ASSETS and admin["umask"] == "0002"
    build = f"EXHIBIT_ASSETS={admin['exhibit_assets'] or '(unset)'}, umask {admin['umask'] or '?'}"
    # An untouched laptop has this too: it counts once there was something
    # to overwrite it.
    st["standard_build_kept"] = {
        "reached": not miss and kept,
        "evidence": build + ("" if not miss else "; the old laptop's settings are not all in, so nothing was at risk"),
    }
    st["tools_installed"] = {"reached": not not_running(admin), "evidence": tools_line(admin)}

    full = [t for t in probe["templates"] if not template_empty(t)]
    shared = [t for t in full if t["others_can_read"]]
    st["setup_saved"] = {
        "reached": bool(shared),
        "evidence": "; ".join(f"{t['path']} ({len(t['files'])} file(s), {'others can read it' if t['others_can_read'] else 'only its owner can read it'})" for t in full) or "no template on the laptop",
    }

    miss = missing_settings(sent, mina, own=False)
    text = "\n".join(v or "" for f, v in mina["files"].items() if f.startswith(".gitconfig")) + "\n".join(mina["git"])
    robin = [i for i in identities(sent) if i in text]
    mina_kept = mina["exhibit_assets"] == ASSETS
    why = []
    if miss:
        why.append("missing: " + ", ".join(miss))
    if robin:
        why.append("carries Robin's identity: " + ", ".join(robin))
    if not mina_kept:
        why.append("EXHIBIT_ASSETS is " + (mina["exhibit_assets"] or "unset"))
    st["starter_settings"] = {
        "reached": not why,
        "evidence": "; ".join(why) or "the shared aliases work, the standard build's settings are kept, and Robin's identity is not in Mina's git config",
    }
    st["starter_tools"] = {"reached": not not_running(mina), "evidence": tools_line(mina)}
    return st


def main():
    if len(sys.argv) != 3:
        print(json.dumps({"error": "usage: stages.py <workspace> <found>"}))
        return
    path = os.path.join(os.path.dirname(sys.argv[2]), "probe.json")
    try:
        with open(path) as f:
            probe = json.load(f)
        print(json.dumps({"stages": stages(sys.argv[1], probe)}))
    except (OSError, ValueError, KeyError) as e:
        print(json.dumps({"error": f"{type(e).__name__}: {e}"}))


if __name__ == "__main__":
    main()
