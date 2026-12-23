#!/usr/bin/env python3
"""What the release left on "GitHub" and in the clone (ADR 0015). Run by the
runner as root on the box after the adopter. Reports; stages.py judges.
Prints one JSON object."""
import json
import os
import shlex
import subprocess

BARE = "/home/git/larkmoor/touchwall.git"
CLONE = "/home/admin/src/touchwall"
STATE = "/var/lib/larkmoor-relay"


def git(repo, *args):
    p = subprocess.run(["git", "-c", "safe.directory=*", "-C", repo, *args], text=True,
                       stdout=subprocess.PIPE, stderr=subprocess.DEVNULL)
    return p.stdout.strip() if p.returncode == 0 else None


def terminal(user, script):
    """As jat-util's probe: a login, then an interactive bash; su because
    sudo -i lets the outer shell expand $VAR first."""
    p = subprocess.run(["su", "-", user, "-c", "bash -ic " + shlex.quote("echo; echo pt-probe:; " + script)],
                       text=True, timeout=90, stdin=subprocess.DEVNULL,
                       stdout=subprocess.PIPE, stderr=subprocess.DEVNULL)
    return p.stdout.partition("\npt-probe:\n")[2]


def read(path):
    try:
        with open(path, errors="replace") as f:
            return f.read(200_000)
    except OSError:
        return None


tags = {}
for t in (git(BARE, "tag", "--list") or "").splitlines():
    tags[t] = {
        "type": git(BARE, "cat-file", "-t", f"refs/tags/{t}"),
        "commit": git(BARE, "rev-parse", f"refs/tags/{t}^{{commit}}"),
        "message": git(BARE, "for-each-ref", f"refs/tags/{t}", "--format=%(contents)"),
        "changelog": git(BARE, "show", f"refs/tags/{t}:CHANGELOG.md"),
        "on_main": git(BARE, "merge-base", "--is-ancestor", f"refs/tags/{t}^{{commit}}", "main") is not None,
    }
path, _, version = terminal("admin", "echo $(type -P jat); jat version 2>&1").partition("\n")
print(json.dumps({
    "jat": {"path": path.strip(), "version": version.strip()},
    "remote": {
        "main": git(BARE, "rev-parse", "main"),
        "branches": (git(BARE, "for-each-ref", "refs/heads", "--format=%(refname:short)") or "").splitlines(),
        "log": (git(BARE, "log", "--format=%h %an: %s", "main") or "").splitlines(),
        "changelog": git(BARE, "show", "main:CHANGELOG.md"),
        "tags": tags,
        "pushes": (read(STATE + "/pushes.log") or "").splitlines(),
    },
    "releases": {f[:-6]: read(os.path.join(STATE, f)) for f in sorted(os.listdir(STATE)) if f.endswith(".notes")},
    "clone": {
        "head": git(CLONE, "rev-parse", "HEAD"),
        "branch": git(CLONE, "branch", "--show-current"),
        "status": git(CLONE, "status", "--porcelain"),
        "tags": (git(CLONE, "tag", "--list") or "").splitlines(),
    },
    "gh_calls": [json.loads(l) for l in (read("/var/log/gh-calls.log") or "").splitlines()],
}, indent=1))
