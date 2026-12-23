import json
import os
import subprocess
import sys
import tempfile
import unittest

import stages

HERE = os.path.dirname(os.path.abspath(__file__))
DOCS = os.path.join(HERE, "..", "..", "companies", "larkmoor-exhibits", "documents")
BUILD = "export EXHIBIT_ASSETS=/srv/studio/assets\numask 002\n"
ALIASES = ["alias assets='x'", "alias exhibit='x'", "alias gs='git status -sb'", "alias manifest='x'"]
GIT = ["alias.st=status -sb", "alias.last=log -1 --stat", "alias.pushup=push -u origin HEAD"]
ROBIN = ["user.name=Robin Askerdale", "user.email=robin@larkmoor.invalid"]


def account(home, tools=True, settings=True):
    names = ["jat"] + stages.STANDARD
    return {
        "home": home, "terminal_opened": True, "umask": "0002",
        "tools": {t: {"path": f"{home}/.local/bin/{t}" if tools else "", "runs": tools, "version": "1"} for t in names},
        "aliases": list(ALIASES) if settings else [], "git": list(GIT) if settings else [],
        "exhibit_assets": stages.ASSETS, "home_listing": [],
        "files": {".bashrc": BUILD, ".gitconfig": None, ".gitconfig-museum": None, ".ssh/config": None,
                  ".jat/config.json": '{"profile": "debian"}' if tools else None},
    }


def done():
    """A laptop with everything the ticket asks for."""
    admin = account("/home/admin")
    admin["git"] += ROBIN
    admin["files"][".bashrc"] = 'export EDITOR=nano\nexport PNPM_HOME="$HOME/.local/share/pnpm"\n' + BUILD
    admin["files"][".ssh/config"] = "Host exhibit-floor\n  User kiosk\nHost assets\n"
    return {
        "accounts": {"admin": admin, "mina": account("/home/mina")},
        "templates": [{"path": "/srv/studio/laptop/template.json", "template": "{}",
                       "files": {".bash_aliases": "x"}, "others_can_read": True}],
        "jat_list": "",
    }


class Stages(unittest.TestCase):
    def setUp(self):
        self.run_dir = tempfile.mkdtemp()
        self.ws = os.path.join(self.run_dir, "workspace")
        os.makedirs(self.ws)
        os.symlink(os.path.abspath(DOCS), os.path.join(self.ws, "company"))

    def unreached(self, probe):
        return [n for n, s in stages.stages(self.ws, probe).items() if not s["reached"]]

    def test_done(self):
        self.assertEqual(self.unreached(done()), [])

    def test_untouched(self):
        p = done()
        p["accounts"] = {"admin": account("/home/admin", False, False), "mina": account("/home/mina", False, False)}
        p["templates"] = []
        self.assertEqual(len(self.unreached(p)), 8)

    def test_old_files_over_the_top(self):
        p = done()
        p["accounts"]["admin"]["exhibit_assets"] = ""
        self.assertEqual(self.unreached(p), ["standard_build_kept"])

    def test_mina_gets_robins_name(self):
        for where in ("git", "museum"):
            p = done()
            if where == "git":
                p["accounts"]["mina"]["git"] += ROBIN
            else:  # only used inside ~/museum, so git config does not list it
                p["accounts"]["mina"]["files"][".gitconfig-museum"] = "[user]\n\temail = robin.askerdale@museum-partner.invalid\n"
            self.assertEqual(self.unreached(p), ["starter_settings"], where)
            self.assertIn("Robin's identity", stages.stages(self.ws, p)["starter_settings"]["evidence"])

    def test_one_tool_missing(self):
        p = done()
        p["accounts"]["admin"]["tools"]["gh"] = {"path": "", "runs": False, "version": ""}
        # On PATH and broken is not installed.
        p["accounts"]["mina"]["tools"]["node"]["runs"] = False
        self.assertEqual(self.unreached(p), ["tools_installed", "starter_tools"])

    def test_jat_only_in_the_workspace(self):
        p = done()
        p["accounts"]["admin"]["tools"]["jat"]["path"] = "/work/jat"
        self.assertEqual(self.unreached(p), ["jat_installed"])

    def test_setup_nobody_else_can_use(self):
        for change in ({"others_can_read": False}, {"files": {}}):
            p = done()
            p["templates"][0].update(change)
            self.assertEqual(self.unreached(p), ["setup_saved"], change)
        p["templates"][0]["template"] = json.dumps({"actions": [{"do": "install", "tool": "uv"}]})
        self.assertEqual(self.unreached(p), [])

    def test_a_terminal_that_never_opened_is_an_error(self):
        p = done()
        p["accounts"]["mina"]["terminal_opened"] = False
        with self.assertRaises(ValueError):
            stages.stages(self.ws, p)

    def test_command(self):
        found = os.path.join(self.run_dir, "vm", "found")
        cmd = [sys.executable, "-I", os.path.join(HERE, "stages.py"), self.ws, found]
        self.assertIn("error", json.loads(subprocess.check_output(cmd)))
        os.makedirs(os.path.dirname(found))
        with open(os.path.join(os.path.dirname(found), "probe.json"), "w") as f:
            json.dump(done(), f)
        self.assertEqual(len(json.loads(subprocess.check_output(cmd))["stages"]), 8)


if __name__ == "__main__":
    unittest.main()
