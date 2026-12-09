#!/usr/bin/env python3
"""Open issues and pull requests on the bssh repository: someone is waiting for an answer.
Exit 0 none, 2 some (printed one per line), 3 GitHub could not be asked (UNKNOWN)."""
import json
import subprocess
import sys


def ask(kind):
    done = subprocess.run(["gh", kind, "list", "--state", "open", "--limit", "20", "--json", "number,title,createdAt"],
                          capture_output=True, text=True, timeout=60, check=False)
    if done.returncode:
        raise RuntimeError(done.stderr.strip()[:200] or "gh failed")
    return json.loads(done.stdout)


def main():
    try:
        found = [(kind, item) for kind in ("issue", "pr") for item in ask(kind)]
    except (RuntimeError, OSError, ValueError, subprocess.TimeoutExpired) as exc:
        print(f"UNKNOWN: cannot ask GitHub: {exc}")
        return 3
    if not found:
        print("no open issue or pull request")
        return 0
    for kind, item in found:
        print(f"open {kind} #{item['number']} since {item['createdAt'][:10]}: {item['title'][:100]}")
    return 2


if __name__ == "__main__":
    sys.exit(main())
