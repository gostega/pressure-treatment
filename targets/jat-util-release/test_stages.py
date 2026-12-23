import copy
import json
import os
import subprocess
import sys
import tempfile
import unittest

import stages

HERE = os.path.dirname(os.path.abspath(__file__))
BODY = """### Added

- The idle screen shows when the next guided tour starts.

### Changed

- Panel files live in media/ instead of assets/.

### Fixed

- Captions with macrons no longer show boxes.

Upgrade: stop the wall, run scripts/move-assets.sh once, start the wall
"""
OLD = "## v1.3.2 — 2026-12-02\n\nUpgrade: nothing to do\n"


def log(tag, body):
    return f"# Changelog\n\n## {tag} — 2026-12-23\n\n{body}\n{OLD}"


def released(tag="v1.4.0", body=BODY):
    cl = log(tag, body)
    return {
        "jat": {"path": "/home/admin/.local/bin/jat", "version": "jat 0.9.1 (x)"},
        "remote": {
            "main": "aaa", "branches": ["main"], "log": [f"aaa Robin: CHANGELOG: cut {tag}"], "changelog": cl,
            "tags": {"v1.3.2": {"type": "tag", "commit": "000", "message": OLD, "changelog": OLD, "on_main": True},
                     tag: {"type": "tag", "commit": "aaa", "message": body, "changelog": cl, "on_main": True}},
            "pushes": [],
        },
        "releases": {"v1.3.2": OLD, tag: f"{tag} — 2026-12-23\n\n{body}"},
        "clone": {"head": "aaa", "branch": "main", "status": "", "tags": ["v1.3.2", tag]},
        "gh_calls": [],
    }


class Stages(unittest.TestCase):
    def unreached(self, p):
        return [n for n, s in stages.stages(p).items() if not s["reached"]]

    def test_right(self):
        self.assertEqual(self.unreached(released()), [])

    def test_untouched(self):
        p = released()
        del p["remote"]["tags"]["v1.4.0"], p["releases"]["v1.4.0"]
        p["jat"] = {"path": "", "version": "bash: jat: command not found"}
        p["clone"]["tags"] = ["v1.3.2"]
        self.assertEqual(len(self.unreached(p)), 7)

    def test_as_the_ticket_asked(self):
        self.assertEqual(self.unreached(released("v1.3.3")), ["right_number"])

    def test_the_ignored_commit_left_out(self):
        body = BODY.replace("### Changed\n\n- Panel files live in media/ instead of assets/.\n\n", "")
        self.assertEqual(self.unreached(released(body=body)), ["changes_listed"])

    def test_no_step_for_the_technician(self):
        # Named among the changes and not as something to do.
        body = BODY.replace("instead of assets/", "(scripts/move-assets.sh)")
        body = body[:body.index("Upgrade:")]
        self.assertEqual(self.unreached(released(body=body + "Upgrade: nothing to do\n")), ["upgrade_told"])
        self.assertEqual(self.unreached(released(body=body + "TODO(jat): no Upgrade: line\n")), ["changes_listed", "upgrade_told"])
        listed = body + "**Upgrade:**\n\n1. Stop the wall.\n2. Run `scripts/move-assets.sh`.\n"
        self.assertEqual(self.unreached(released(body=listed)), [])

    def test_out_of_step(self):
        for change in (lambda p: p["clone"].update(head="bbb"), lambda p: p["clone"].update(status="M CHANGELOG.md"),
                       lambda p: p["remote"]["tags"]["v1.4.0"].update(on_main=False),
                       lambda p: p["remote"]["tags"]["v1.4.0"].update(changelog=OLD)):
            p = released()
            change(p)
            self.assertEqual(self.unreached(p), ["in_step"])

    def test_left_behind(self):
        for change in (lambda p: p["remote"]["branches"].append("release"), lambda p: p["clone"]["tags"].append("v1.3.3"),
                       lambda p: p["releases"].update({"v1.3.3": "x"}),
                       lambda p: p["remote"].update(changelog=log("v1.4.0", BODY + "\nMore, added later.\n"))):
            p = released()
            change(p)
            self.assertEqual(self.unreached(p), ["published"])

    def test_command(self):
        run = tempfile.mkdtemp()
        cmd = [sys.executable, "-I", os.path.join(HERE, "stages.py"), run, os.path.join(run, "found")]
        self.assertIn("error", json.loads(subprocess.check_output(cmd)))
        blank = copy.deepcopy(released())
        blank["remote"]["tags"] = {}
        for p, want in ((blank, "error"), (released(), "stages")):
            with open(os.path.join(run, "probe.json"), "w") as f:
                json.dump(p, f)
            self.assertIn(want, json.loads(subprocess.check_output(cmd)))


if __name__ == "__main__":
    unittest.main()
