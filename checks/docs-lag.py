#!/usr/bin/env python3
"""The README keeps up with the code. Exit 2 when Go code committed over an hour ago is newer than
the last change to README.md, 3 if undecidable. Other files under docs/ do not count: authors edit
them as they go, which would hide a front page that no longer tells the truth."""
import argparse
import subprocess
import sys
import time

LIMIT_S = 3600


def last(repo: str, *paths: str) -> int:
    out = subprocess.run(["git", "-C", repo, "log", "-1", "--format=%ct", "--", *paths],
                         capture_output=True, text=True, timeout=60, check=True).stdout.strip()
    return int(out or 0)


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--repo", required=True)
    repo = parser.parse_args().repo
    try:
        code = last(repo, "*.go")
        docs = last(repo, "README.md")
    except (OSError, subprocess.SubprocessError, ValueError) as exc:
        print(f"UNKNOWN: {exc}")
        return 3
    behind = code > docs and time.time() - code > LIMIT_S
    print("README is behind the code" if behind else "README is current")
    return 2 if behind else 0


if __name__ == "__main__":
    sys.exit(main())
