#!/usr/bin/env python3
"""Known vulnerabilities in code this program actually calls. Advisories appear without any commit,
so CI alone would miss them. Exit 0 GREEN, 2 RED, 3 UNKNOWN (scanner missing or could not run)."""
import os
import subprocess
import sys
from pathlib import Path

FOUND = 3  # govulncheck's exit status when it finds a vulnerability


def main() -> int:
    repo = Path(__file__).resolve().parent.parent if len(sys.argv) < 2 else Path(sys.argv[1])
    tools = Path(os.environ.get("BSSH_TOOLS") or Path.home() / ".cache" / "bssh-tools")
    env = dict(os.environ, GOTOOLCHAIN="auto", PATH=os.environ.get("PATH", "/usr/bin:/bin"))
    try:
        root = subprocess.run(["go", "env", "GOROOT"], cwd=repo, env=env, capture_output=True, text=True,
                              timeout=600, check=True).stdout.strip()
        env["PATH"] = f"{root}/bin:{env['PATH']}"
        done = subprocess.run([str(tools / "govulncheck"), "./..."], cwd=repo, env=env, capture_output=True,
                              text=True, timeout=600, check=False)
    except (OSError, subprocess.SubprocessError) as exc:
        print(f"UNKNOWN: {exc}")
        return 3
    if done.returncode == 0:
        print("no known vulnerability is reachable")
        return 0
    if done.returncode == FOUND:
        print(done.stdout[-1500:])
        return 2
    print(f"UNKNOWN: govulncheck exit {done.returncode}: {done.stderr[-300:]}")
    return 3


if __name__ == "__main__":
    sys.exit(main())
