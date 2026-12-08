#!/usr/bin/env python3
"""Test containers stay within the safety rules. Exit 2 when a bssh-* container is older than two
hours, privileged, without a memory limit or with a writable host mount; 3 if Docker cannot be read."""
import datetime
import json
import subprocess
import sys

MAX_AGE_S = 7200


def docker(*args: str) -> str:
    return subprocess.run(["docker", *args], capture_output=True, text=True, timeout=60, check=True).stdout


def main() -> int:
    try:
        ids = docker("ps", "-aq", "--filter", "name=bssh-").split()
        found = json.loads(docker("inspect", *ids)) if ids else []
    except (OSError, subprocess.SubprocessError, ValueError) as exc:
        print(f"UNKNOWN: {exc}")
        return 3
    now = datetime.datetime.now(datetime.timezone.utc)
    bad = []
    for item in found:
        name = item["Name"].lstrip("/")
        born = datetime.datetime.fromisoformat(item["Created"][:19] + "+00:00")
        host = item["HostConfig"]
        if (now - born).total_seconds() > MAX_AGE_S:
            bad.append(f"{name}: left over")
        if host.get("Privileged"):
            bad.append(f"{name}: privileged")
        if not host.get("Memory"):
            bad.append(f"{name}: no memory limit")
        if any(m.get("Type") == "bind" and m.get("RW") for m in item.get("Mounts", [])):
            bad.append(f"{name}: writable host mount")
    print("; ".join(bad) or f"{len(found)} test container(s), all within rules")
    return 2 if bad else 0


if __name__ == "__main__":
    sys.exit(main())
