#!/usr/bin/env python3
"""The README keeps up with the code. Exit 2 when Go code committed over an hour ago is newer than
the last change to README.md and has been waiting that long, 3 if undecidable. Other files under
docs/ do not count: authors edit them as they go, which would hide a front page that no longer
tells the truth. Only *.go counts as code, so a shell or docs change never turns this RED by
itself, and *_test.go is left out: a test can pin a wording but cannot change what the README
tells a person."""
import argparse
import subprocess
import sys
import time

LIMIT_S = 3600


def times(repo: str, *args: str) -> list[int]:
    out = subprocess.run(["git", "-C", repo, "log", "--format=%ct", *args], capture_output=True, text=True,
                         timeout=60, check=True).stdout
    return [int(line) for line in out.split()]


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--repo", required=True)
    repo = parser.parse_args().repo
    try:
        readme = subprocess.run(["git", "-C", repo, "log", "-1", "--format=%H", "--", "README.md"],
                                capture_output=True, text=True, timeout=60, check=True).stdout.strip()
        waiting = times(repo, f"{readme}..HEAD" if readme else "HEAD", "--", "*.go", ":(exclude)*_test.go")
    except (OSError, subprocess.SubprocessError, ValueError) as exc:
        print(f"UNKNOWN: {exc}")
        return 3
    behind = bool(waiting) and time.time() - min(waiting) > LIMIT_S
    print("README is behind the code" if behind else "README is current")
    return 2 if behind else 0


if __name__ == "__main__":
    sys.exit(main())
