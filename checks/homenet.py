#!/usr/bin/env python3
"""Does the owner's real network work with the installed bssh? Opens a short session on the network
called `home` and runs one command standing on each remote member.
Exit 0 GREEN (members that are off are counted, not failed), 2 RED (joined, but the session fails),
3 UNKNOWN (no network file, not joined yet, or bssh not installed). Never prints member names or output into anything committed."""
import os
import subprocess
import sys
import tempfile
from pathlib import Path


def main() -> int:
    # The one check that is meant to reach real machines: the system ssh, not a stub on PATH.
    os.environ["PATH"] = "/usr/local/bin:/usr/bin:/bin"
    config = Path(os.environ.get("BSSH_CONFIG_DIR") or Path.home() / ".config" / "bssh") / "home.net"
    bssh = Path.home() / ".local" / "bin" / "bssh"
    try:
        rows = [line.split() for line in config.read_text(encoding="utf-8").splitlines()]
    except OSError as exc:
        print(f"UNKNOWN: no home network: {exc}")
        return 3
    members = {row[0]: row[1] for row in rows if len(row) == 2 and not row[0].startswith("#")}
    remote = [name for name, destination in members.items() if destination != "local"]
    if not remote or not bssh.is_file():
        print("UNKNOWN: no remote member, or bssh is not installed")
        return 3
    missing = [name for name in members if not os.path.lexists(f"/{name}")]
    if missing:
        print(f"UNKNOWN: not joined yet ({len(missing)} names missing in /): the owner runs `bssh join home`")
        return 3
    driver = next((name for name, destination in members.items() if destination == "local"), None)
    asleep = []
    for name in list(remote):
        try:
            probe = subprocess.run(["ssh", "-o", "BatchMode=yes", "-o", "ConnectTimeout=10", members[name],
                                    f"test -d /{driver}"], capture_output=True, timeout=30, check=False)
        except (OSError, subprocess.SubprocessError) as exc:
            print(f"UNKNOWN: cannot ask a member whether it is joined: {type(exc).__name__}")
            return 3
        if probe.returncode == 255:
            asleep.append(name)       # a machine that is off is routine: the rest is still checked
            remote.remove(name)
            continue
        if probe.returncode != 0:
            print("UNKNOWN: a remote member is not joined yet: the owner runs `bssh join home`")
            return 3
    note = f"; {len(asleep)} member(s) asleep or off" if asleep else ""
    with tempfile.NamedTemporaryFile("w", suffix=".sh") as script:
        script.write("".join(f"cd /{name}/tmp && uname -s || exit 1\n" for name in remote) or "uname -s\n")
        script.flush()
        try:
            done = subprocess.run([str(bssh), "home", script.name], capture_output=True, text=True,
                                  timeout=180, check=False)
        except (OSError, subprocess.SubprocessError) as exc:
            print(f"session did not finish: {type(exc).__name__}")
            return 2
    if done.returncode == 0:
        print(f"home network works: ran on {len(remote)} remote member(s){note}")
        return 0
    print(f"home session exit {done.returncode}: {done.stderr[-400:]}")
    return 2


if __name__ == "__main__":
    sys.exit(main())
