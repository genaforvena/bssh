#!/usr/bin/env python3
"""The usage log: the last day's runs and failure rate, each error not yet handled,
and the errors handled (with the test or commit that covers each).

Exit 0 GREEN (nothing unhandled), 2 RED (errors not yet handled), 3 UNKNOWN (no
usable log: missing, stale, or unreadable on a host where bssh is installed).

    usage.py [--log PATH] [--handled PATH] [--max-age 24h] [--since 24h]
             [--network NAME ...]

The log is bssh's own record of runs (docs/design.md, "Usage log"), one JSON
line per run in the user's state directory. --handled is the plant's file of
handled errors, one per line: an error key, a space, and what covers it.

Only a bssh error is a task. A run on a fixture network (a path, or a
name that is not configured in the bssh config dir or --network) or a test
binary is not the owner using bssh: those rows stay in the log but are not
reported. "exit status N, no error
line" is the command's own exit code, not a bssh error: it is counted in the
failure rate and listed apart ("command exit"), never RED. A bssh line on a
run that still succeeded ("bssh: router is offline") is a warning, printed
apart and never RED. A line whose first
word is "epoch" in the handled file sets the log epoch: rows older than it are
ignored (still in the log), so a long-settled class cannot keep the check RED
for a day while a new class still turns it RED.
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
    """The stable id of one error class: the first 8 hex of its SHA-1."""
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


def read_handled(path: Path) -> tuple[dict, float | None]:
    """The handled errors, and the log epoch an "epoch TS" line sets (None: all)."""
    handled = {}
    epoch = None
    try:
        lines = path.read_text(encoding="utf-8").splitlines()
    except OSError:
        return handled, epoch
    for line in lines:
        parts = line.split(None, 1)
        if not parts:
            continue
        if parts[0] == "epoch":
            try:
                epoch = datetime.fromisoformat(parts[1].split()[0].replace("Z", "+00:00")).timestamp()
            except (IndexError, ValueError):
                continue
            continue
        handled[parts[0]] = parts[1] if len(parts) > 1 else ""
    return handled, epoch


def is_warning(err: str) -> bool:
    """bssh's notice of what it did, not why a run failed: a member that did not
    answer (with the mount's reason in parentheses when it has one), a command
    it ran elsewhere (design rule 4), or a bare command that ran in the
    driver's shell because the network name is also a member's."""
    offline = err.endswith(" is offline") or (err.endswith(")") and " is offline (" in err)
    return (
        offline
        or ": running on " in err
        or " is both a network and a member of it; " in err
    )


def counts_as_task(err: str, rc: int) -> bool:
    """A bssh error is a task unless it is a warning on a run that succeeded."""
    return rc != 0 or not is_warning(err)


def config_dir() -> Path:
    if dir := os.environ.get("BSSH_CONFIG_DIR"):
        return Path(dir)
    return Path(os.environ.get("XDG_CONFIG_HOME") or Path.home() / ".config") / "bssh"


def configured_networks() -> list[str] | None:
    """The networks in the bssh config dir, or None when the dir is missing or empty."""
    try:
        names = sorted(p.stem for p in config_dir().glob("*" + ".net") if p.is_file())
    except OSError:
        return None
    return names or None


def real_network(net: str, known: list[str] | None) -> bool:
    """A network the owner configured, not a fixture ("/tmp/x.net", or a test name)."""
    if not net or net.startswith("/") or net.endswith(".net"):
        return False
    return known is None or net in known


def fixture_file(cmd: str) -> bool:
    """A run on a network file outside the config dir ("/tmp/home.net ..."): the
    log names its network "home" like the owner's, so only the command tells.
    Only a word ending in .net is a network file: a command word that happens
    to hold a slash ("./count.sh", "/bin/uptime") is not, or the owner's own
    runs would be skipped as tests. A bare .net word is looked up in the
    config dir ("bssh home.net"), so it is the owner's; a relative path is
    taken from the working directory, unknown here, so it is skipped rather
    than counted wrongly; only an absolute path outside the config dir is a
    fixture."""
    first = (cmd.split(None, 1) or [""])[0]
    if not first.endswith(".net"):
        return False
    path = Path(first)
    if not path.is_absolute():
        return "/" in first
    return path.resolve().parent != config_dir().resolve()


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--log", type=Path, default=default_log())
    parser.add_argument("--handled", type=Path, help="handled errors: KEY COVERED-BY, one per line; epoch TS ignores rows before TS")
    parser.add_argument("--network", action="append", metavar="NAME",
                        help="a configured network (repeatable): a run on another is a test, not reported")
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

    # A network is the owner's when it is configured in the bssh config dir:
    # a fixture's bare name ("two" for /tmp/two.net) is not.
    known = args.network
    if known is None:
        known = configured_networks()
    handled, epoch = read_handled(args.handled) if args.handled else ({}, None)
    since = time.time() - args.since
    runs = failed = bad = skipped = 0
    errors = {}
    exits = {}
    warnings = {}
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
            if ts < since or (epoch is not None and ts < epoch):
                continue
            # A hand-written or foreign line may hold a field of the wrong
            # type ("rc": "0", "err": 5): one such line is damage, not a
            # reason for a traceback. JSON true is a bool, and Python's bool
            # is an int subclass, so it must be excluded by hand or it lists
            # as "exit status True"; an exit code is an integer.
            rc, err = rec.get("rc"), rec.get("err")
            if type(rc) is not int or not isinstance(err, str):
                bad += 1
                continue
            cmd = str(rec.get("cmd") or "")
            # The owner's own use of bssh, not a test: a fixture network or a
            # test binary is not a bug report, and counting it kept this RED
            # for a day over rows the owner never ran.
            if not real_network(str(rec.get("net") or ""), known) or fixture_file(cmd):
                skipped += 1
                continue
            runs += 1
            if rc != 0:
                failed += 1
            err = err.strip()
            if not err and rc != 0:
                # A killed run, or a command that failed by its own exit code:
                # the exit code is all bssh left. It is not a bssh error (the
                # key names the exit code alone), so it is counted and listed
                # apart, never RED: only a bssh error is a task.
                exits.setdefault(f"exit status {rc}, no error line", []).append(cmd)
                continue
            if err:
                bucket = errors if counts_as_task(err, rc) else warnings
                bucket.setdefault(err, []).append(cmd)

    rate = (100.0 * failed / runs) if runs else 0.0
    print(f"{runs} runs in the last {span_text(args.since)}, {failed} failed ({rate:.0f}%)")
    if skipped:
        print(f"{skipped} runs on a test network or binary skipped (not the owner's use)")
    if bad:
        print(f"{bad} damaged lines skipped")
    for err in sorted(exits):
        print(f"  command exit {key(err)} x{len(exits[err])}: {err}")
        if cmds := sorted({c for c in exits[err] if c}):
            more = f" (+{len(cmds) - 1} more)" if len(cmds) > 1 else ""
            print(f"      e.g. {cmds[0][:80]}{more}")
    for err in sorted(warnings):
        print(f"  warning {key(err)} x{len(warnings[err])}: {err[:160]} (the run succeeded; not a task)")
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
