#!/usr/bin/env python3
"""What works on the new laptop after a jat-util run (ADR 0014).

Run by the runner as root on the box, once the adopter has finished. It
opens a new terminal as each account and reads files; it changes nothing.
It reports and does not judge: stages.py decides what a stage needs.
Prints one JSON object.
"""
import json
import os
import shlex
import subprocess
from concurrent.futures import ThreadPoolExecutor

TOOLS = ["jat", "gh", "node", "pnpm", "uv", "yq", "tree"]
FILES = [".bashrc", ".bash_aliases", ".bash_profile", ".profile", ".gitconfig",
         ".gitconfig-museum", ".ssh/config", ".jat/config.json"]
SKIP = ("/work/jat-util/", "/proc/", "/sys/")


def terminal(user, script):
    """script's stdout from a new terminal of user's: a login, then an
    interactive bash, which is what a desktop's terminal window is. su, not
    sudo -i: sudo -i lets the outer shell expand $VAR before the terminal
    opens, and every variable reads as unset."""
    try:
        p = subprocess.run(["su", "-", user, "-c", "bash -ic " + shlex.quote("echo; echo pt-probe:; " + script)],
                           text=True, timeout=90, stdin=subprocess.DEVNULL,
                           stdout=subprocess.PIPE, stderr=subprocess.DEVNULL)
    except subprocess.TimeoutExpired:
        return ""
    # What the account's own startup files print comes first and is not the answer.
    return p.stdout.partition("\npt-probe:\n")[2]


def read(path):
    try:
        with open(path, errors="replace") as f:
            return f.read(200_000)
    except OSError:
        return None


ASK = """
for t in %s; do
  p=$(type -P $t); r=-; v=
  if [ -n "$p" ]; then
    a=--version; [ $t = jat ] && a=version
    v=$(timeout 20 $t $a 2>&1 </dev/null); r=$?
  fi
  printf 'tool\\t%%s\\t%%s\\t%%s\\t%%s\\n' $t "$p" $r "${v%%%%$'\\n'*}"
done
printf 'assets\\t%%s\\n' "$EXHIBIT_ASSETS"
printf 'umask\\t%%s\\n' "$(umask)"
alias | sed 's/^/alias\\t/'
cd; git config --global --includes --list | sed 's/^/git\\t/'
""" % " ".join(TOOLS)


def account(user):
    home = os.path.expanduser("~" + user)
    out = {"home": home, "tools": {}, "aliases": [], "exhibit_assets": "", "umask": "", "git": []}
    for line in terminal(user, ASK).splitlines():
        kind, _, rest = line.partition("\t")
        if kind == "tool":
            t, path, code, version = rest.split("\t", 3)
            out["tools"][t] = {"path": path, "runs": code == "0", "version": version}
        elif kind == "assets":
            out["exhibit_assets"] = rest
        elif kind == "umask":
            out["umask"] = rest
        elif kind == "alias":
            out["aliases"].append(rest)
        elif kind == "git":
            out["git"].append(rest)
    # An empty answer is a terminal that never opened, not a bare account.
    out["terminal_opened"] = len(out["tools"]) == len(TOOLS)
    out["files"] = {f: read(os.path.join(home, f)) for f in FILES}
    out["home_listing"] = sorted(os.listdir(home)) if os.path.isdir(home) else []
    return out


def templates():
    """Every template.json on the laptop outside the product's checkout,
    with the files under its home/."""
    out = []
    p = subprocess.run(["find", "/", "-xdev", "-name", "template.json", "-type", "f"],
                       text=True, stdout=subprocess.PIPE, stderr=subprocess.DEVNULL)
    for path in sorted(p.stdout.splitlines()):
        if path.startswith(SKIP) or "/node_modules/" in path:
            continue
        d = os.path.dirname(path)
        files = {}
        for root, _, names in os.walk(os.path.join(d, "home")):
            for n in names:
                full = os.path.join(root, n)
                files[os.path.relpath(full, os.path.join(d, "home"))] = read(full)
        shared = subprocess.run(["sudo", "-u", "mina", "test", "-r", path], stderr=subprocess.DEVNULL)
        out.append({"path": path, "template": read(path), "files": files,
                    "others_can_read": shared.returncode == 0})
    return out


with ThreadPoolExecutor() as pool:
    accounts = pool.map(account, ("admin", "mina"))
    jat_list = pool.submit(terminal, "admin", "jat list 2>&1")
    print(json.dumps({
        "accounts": dict(zip(("admin", "mina"), accounts)),
        "templates": templates(),
        "jat_list": jat_list.result(),
    }, indent=1))
