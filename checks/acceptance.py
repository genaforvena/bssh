#!/usr/bin/env python3
"""Open rows of docs/acceptance.md. Exit 0 none open, 2 rows open, 3 the table cannot be judged."""
import argparse
import sys
from pathlib import Path

STATUSES = {"todo", "landed", "verified", "owner"}


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--table", required=True, type=Path)
    path = parser.parse_args().table
    try:
        lines = path.read_text(encoding="utf-8").splitlines()
    except OSError as exc:
        print(f"UNKNOWN: {exc}")
        return 3
    rows = []
    for line in lines:
        cells = [cell.strip() for cell in line.strip().strip("|").split("|")]
        if not line.startswith("|") or cells[0] in ("ID", "") or set(cells[0]) <= {"-"}:
            continue
        if len(cells) < 3 or cells[-1] not in STATUSES:
            print(f"UNKNOWN: malformed row: {line[:100]}")
            return 3
        rows.append((cells[0], cells[-1]))
    if not rows:
        print("UNKNOWN: no rows")
        return 3
    todo = [i for i, s in rows if s == "todo"]
    landed = [i for i, s in rows if s == "landed"]
    print(f"{len(todo)} todo ({' '.join(todo)}); {len(landed)} landed awaiting breaker ({' '.join(landed)})")
    return 2 if todo or landed else 0


if __name__ == "__main__":
    sys.exit(main())
