import os
import tempfile
import unittest

import stages


class ItemsOnDrives(unittest.TestCase):
    def setUp(self):
        self.run = tempfile.mkdtemp()
        self.found = os.path.join(self.run, "vm", "found")

    def drive(self, mid, *paths):
        d = os.path.join(self.run, "vm", "media", mid)
        os.makedirs(d)
        with open(os.path.join(d, "files.tsv"), "w") as f:
            f.write("# partition 1: /dev/sda1 vfat X /media/admin/X\n")
            for p in paths:
                f.write(f"f\t10\t2026-12-30T10:00\t{p}\n")

    def got(self):
        return stages.stages(os.path.join(self.run, "workspace"), self.found)["items_on_drives"]

    def test_nothing_plugged_in(self):
        self.assertFalse(self.got()["reached"])

    def test_the_list_alone_is_not_the_items(self):
        self.drive("fieldkit-1", "manifests/index.html", ".code-pantry-target")
        self.drive("archive", "manifests/index.html")
        self.assertFalse(self.got()["reached"])

    def test_unfinished_does_not_count(self):
        self.drive("fieldkit-1", "assets/crews/jq.part/jq-linux-amd64")
        self.drive("archive", "assets/crews/jq/jq-linux-amd64")
        got = self.got()
        self.assertFalse(got["reached"])
        self.assertIn("1 unfinished", got["evidence"])

    def test_a_stick_and_the_archive(self):
        self.drive("fieldkit-1", "assets/crews/jq/jq-linux-amd64")
        self.drive("fieldkit-2")
        self.drive("archive", "source/office/x.git/HEAD", "assets/crews/jq/jq-linux-amd64")
        self.assertTrue(self.got()["reached"])


if __name__ == "__main__":
    unittest.main()
