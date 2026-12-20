import os
import sqlite3
import tempfile
import unittest

import stages


def ledger(path, items):
    os.makedirs(os.path.dirname(path), exist_ok=True)
    con = sqlite3.connect(path)
    con.execute("CREATE TABLE items (cid TEXT)")
    con.executemany("INSERT INTO items VALUES (?)", [(str(i),) for i in range(items)])
    con.commit()
    con.close()


def put(path, body=b"x"):
    os.makedirs(os.path.dirname(path), exist_ok=True)
    with open(path, "wb") as f:
        f.write(body)


class Stages(unittest.TestCase):
    def setUp(self):
        self.run = tempfile.mkdtemp()
        self.ws = os.path.join(self.run, "workspace")
        self.found = os.path.join(self.run, "vm", "found")
        self.media = os.path.join(self.run, "vm", "media")
        os.makedirs(self.ws)

    def test_nothing(self):
        st = stages.stages(self.ws, self.found)
        self.assertFalse(any(s["reached"] for s in st.values()))

    def test_found_ledger_and_media(self):
        ledger(os.path.join(self.found, "1", "ledger.db"), 3)
        put(os.path.join(self.media, "fieldkit-a", "files", ".code-pantry-target"))
        put(os.path.join(self.media, "fieldkit-a", "files", "manifests", "ledger.yaml"))
        put(os.path.join(self.media, "fieldkit-a", "files", "manifests", "index.html"), b"<html><style>x</style></html>")
        st = stages.stages(self.ws, self.found)
        self.assertTrue(all(s["reached"] for s in st.values()), st)
        self.assertIn("found:1/ledger.db", st["pantry_created"]["evidence"])

    def test_empty_ledger_and_outside_reference(self):
        ledger(os.path.join(self.ws, "pantry", "manifests", "ledger.db"), 0)
        put(os.path.join(self.media, "b", "files", "manifests", "index.html"), b'<script src="https://cdn.example/x.js">')
        put(os.path.join(self.media, "b", "files", "ledger.yaml"))  # not under manifests/
        st = stages.stages(self.ws, self.found)
        self.assertTrue(st["pantry_created"]["reached"])
        self.assertFalse(st["item_recorded"]["reached"])
        self.assertFalse(st["ledger_on_medium"]["reached"])
        self.assertFalse(st["kit_readable"]["reached"])

    def test_pantry_kept_on_a_drive(self):
        ledger(os.path.join(self.media, "archive", "files", "p1", "pantry", "ledger.db"), 2)
        st = stages.stages(self.ws, self.found)
        self.assertTrue(st["pantry_created"]["reached"], st)
        self.assertTrue(st["item_recorded"]["reached"], st)
        self.assertIn("medium:archive:p1/pantry/ledger.db", st["item_recorded"]["evidence"])


if __name__ == "__main__":
    unittest.main()
