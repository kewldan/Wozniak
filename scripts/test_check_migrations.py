import unittest

from check_migrations import check


class MigrationHistoryTest(unittest.TestCase):
    original = "00008_host_metrics.sql"
    blob = b"100644 blob a"
    base = {original: blob}

    def test_append(self):
        check(self.base, self.base)
        check(self.base, {**self.base, "00009_a.sql": self.blob, "00010_b.sql": self.blob})

    def test_immutable_history(self):
        for tree in ({}, {self.original: b"100644 blob b"}, {"00008_renamed.sql": self.blob}):
            with self.subTest(tree=tree), self.assertRaisesRegex(ValueError, self.original):
                check(self.base, tree)

    def test_next_version(self):
        for name in ("00008_extra.sql", "00010_gap.sql", "9_short.sql", "00009_nested/a.sql"):
            with self.subTest(name=name), self.assertRaisesRegex(ValueError, "00009_"):
                check(self.base, {**self.base, name: self.blob})
        with self.assertRaisesRegex(ValueError, "00010_"):
            check(self.base, {**self.base, "00009_a.sql": self.blob, "00009_b.sql": self.blob})
