#!/usr/bin/env python3
"""The usage log: the last day's runs and failure rate, each error not yet handled,
and the errors handled (with the test or commit that covers each).

Exit 0 GREEN (nothing unhandled), 2 RED (errors not yet handled), 3 UNKNOWN (no
usable log: missing, stale, or unreadable on a host where bssh is installed).

    usage.py [--log PATH] [--handled PATH] [--max-age 24h] [--since 24h]

The log is bssh's own record of runs (docs/design.md, "Usage log"), one JSON
line per run in the user's state directory. --handled is the plant's file of
handled errors, one per line: an error key, a space, and what covers it.
"""
import argparse
import hashlib
import json
import os
import subprocess
import sys
import time
from datetime import datetime
from pathlib import Path


def default_log() -> Path:
    base = Path(os.environ.get("XDG_STATE_HOME") or Path.home() / ".local" / "state")
    return base / "bssh" / "usage.jsonl"


def key(err: str) -> str:
    """The stable id of one error class: the first 8 hex of its SHA-1, as
    operator/stumbles.py keys the owner's failed commands."""
    return hashlib.sha1(err.encode()).hexdigest()[:8]


def parse_duration(text: str) -> float:
    """24h, 90m, 3600s or 2d, in seconds."""
    try:
        value, unit = float(text[:-1]), text[-1]
        return value * {"s": 1, "m": 60, "h": 3600, "d": 86400}[unit]
    except (ValueError, IndexError, KeyError):
        raise argparse.ArgumentTypeError(f"{text!r} is not a duration: use 24h, 90m, 3600s or 2d") from None


def span_text(seconds: float) -> str:
    """A duration a person reads: 86400.0 -> 24h."""
    for unit, size in (("d", 86400), ("h", 3600), ("m", 60)):
        if seconds >= size and seconds % size == 0:
            return f"{int(seconds / size)}{unit}"
    return f"{int(seconds)}s"


def bssh_installed() -> bool:
    try:
        return subprocess.run(["sh", "-c", "command -v bssh"], capture_output=True, timeout=10).returncode == 0
    except (OSError, subprocess.SubprocessError):
        return False


def read_handled(path: Path) -> dict:
    handled = {}
    try:
        lines = path.read_text(encoding="utf-8").splitlines()
    except OSError:
        return handled
    for line in lines:
        parts = line.split(None, 1)
        if parts:
            handled[parts[0]] = parts[1] if len(parts) > 1 else ""
    return handled


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--log", type=Path, default=default_log())
    parser.add_argument("--handled", type=Path, help="handled errors: KEY COVERED-BY, one per line")
    parser.add_argument("--max-age", type=parse_duration, default="24h", help="the log is stale past this age (default 24h)")
    parser.add_argument("--since", type=parse_duration, default="24h", help="the span reported (default 24h)")
    args = parser.parse_args()

    if not bssh_installed():
        print(f"UNKNOWN: bssh is not installed for {Path.home()}, so a missing log means nothing")
        return 3
    try:
        st = args.log.stat()
    except OSError as exc:
        print(f"UNKNOWN: no usage log at {args.log}: {exc}")
        return 3
    age = time.time() - st.st_mtime
    if age > args.max_age:
        print(f"UNKNOWN: the usage log is stale: last written {age / 3600:.1f}h ago ({args.log})")
        return 3

    since = time.time() - args.since
    runs = failed = bad = 0
    errors = {}
    try:
        fh = args.log.open(encoding="utf-8", errors="replace")
    except OSError as exc:
        print(f"UNKNOWN: cannot read {args.log}: {exc}")
        return 3
    with fh:
        for line in fh:
            try:
                rec = json.loads(line)
                ts = datetime.fromisoformat(rec["ts"].replace("Z", "+00:00")).timestamp()
            except (ValueError, KeyError, TypeError, AttributeError):
                bad += 1
                continue
            if ts < since:
                continue
            # A hand-written or foreign line may hold a field of the wrong
            # type ("rc": "0", "err": 5): one such line is damage, not a
            # reason for a traceback.
            rc, err = rec.get("rc"), rec.get("err")
            if not isinstance(rc, int) or not isinstance(err, str):
                bad += 1
                continue
            runs += 1
            if rc != 0:
                failed += 1
            err = err.strip()
            if not err and rc != 0:
                # A killed run, or one that failed before it could print: the
                # exit code is all bssh left, so it must still be listed, or
                # the check goes green with failures it never names. The key
                # stays the exit code alone: a command's own exit status is
                # not a bssh error, and the proof below names the commands.
                err = f"exit status {rc}, no error line"
            if err:
                errors.setdefault(err, []).append(str(rec.get("cmd") or ""))

    rate = (100.0 * failed / runs) if runs else 0.0
    print(f"{runs} runs in the last {span_text(args.since)}, {failed} failed ({rate:.0f}%)")
    if bad:
        print(f"{bad} damaged lines skipped")
    handled = read_handled(args.handled) if args.handled else {}
    for err in sorted(errors):
        mark = "handled" if key(err) in handled else "NOT HANDLED"
        print(f"  {mark} {key(err)} x{len(errors[err])}: {err[:160]}")
        if key(err) in handled:
            print(f"      covered by {handled[key(err)]}")
            continue
        # The key is the error alone, so one class gathers several commands;
        # naming one is what lets a person tell a bssh bug from a command
        # that exits non-zero by its own choice.
        if cmds := sorted({c for c in errors[err] if c}):
            more = f" (+{len(cmds) - 1} more)" if len(cmds) > 1 else ""
            print(f"      e.g. {cmds[0][:80]}{more}")
    unhandled = [e for e in errors if key(e) not in handled]
    if unhandled:
        print(f"{len(unhandled)} error classes not handled: fix one, add a test that fails without the fix, "
              "then record it in the handled file")
        return 2
    return 0


if __name__ == "__main__":
    sys.exit(main())
