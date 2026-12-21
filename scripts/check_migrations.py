"""Check the migration tree of a PR merge commit against its base."""

import re
import subprocess
import sys

DIRECTORY = "db/migrations/"
MIGRATION = re.compile(r"([0-9]{5})_[^/]+\.sql")


def tree(revision):
    listing = subprocess.check_output(
        ["git", "ls-tree", "-rz", revision, "--", DIRECTORY]
    )
    files = {}
    for entry in listing.split(b"\0"):
        if entry:
            metadata, path = entry.split(b"\t", 1)
            files[path.decode().removeprefix(DIRECTORY)] = metadata
    return files


def check(base, current):
    for name, metadata in base.items():
        if current.get(name) != metadata:
            raise ValueError(
                f"{DIRECTORY}{name} already exists in the base branch. "
                "Restore it and add a new migration instead."
            )

    latest = max(
        (int(m[1]) for name in base if (m := MIGRATION.fullmatch(name))),
        default=0,
    )
    for name in sorted(current.keys() - base.keys()):
        latest += 1
        match = MIGRATION.fullmatch(name)
        if not current[name].startswith(b"100644 blob "):
            raise ValueError(f"{DIRECTORY}{name} must be a regular SQL file.")
        if not match or int(match[1]) != latest:
            raise ValueError(
                f"Invalid migration {DIRECTORY}{name}. "
                f"Expected {latest:05d}_description.sql."
            )


if __name__ == "__main__":
    try:
        check(tree(sys.argv[1]), tree("HEAD"))
    except ValueError as error:
        sys.exit(f"Migration check failed: {error}")
