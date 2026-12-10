#!/bin/sh
# Row 11.5: the old terminal-window scraping for failed commands is removed once
# 11.4 is verified: one source of truth for how bssh is used.
#
#   tests/harness/row-11.5.sh
#
# The scraping was the `stumbles` duty (tmux capture-pane on the owner's windows)
# running the site's operator/stumbles.py. This checks the repository side of its
# removal, deterministically and without the site:
#   - duties.json has a `usage` duty, which reads the usage log, and no
#     `stumbles` duty;
#   - no tracked file runs a window scraper for failed commands: no reference to
#     stumbles.py, and capture-pane only where a tmux test drives tmux itself
#     (tests/harness/row-9.4.sh);
#   - the usage check is the reader that reports unhandled errors.
# The gitignored site keeps history (walls, wakes, releases) that names the
# retired scraper; history is not a living detector, so only tracked files count.
set -eu
root=$(CDPATH= cd -- "$(dirname "$0")/../.." && pwd)
cd "$root"

python3 - <<'PY' || exit 1
import json, sys
duties = json.load(open("duties.json", encoding="utf-8"))["duties"]
names = [d["name"] for d in duties]
if "stumbles" in names:
    sys.exit("row 11.5: the scraping duty is still in duties.json")
if "usage" not in names:
    sys.exit("row 11.5: duties.json has no usage duty")
usage = next(d for d in duties if d["name"] == "usage")
command = " ".join(usage["command"])
if "checks/usage.py" not in command:
    sys.exit(f"row 11.5: the usage duty does not run the usage check: {command}")
PY

tracked=$(git ls-files) || { echo "row 11.5: not a git checkout" >&2; exit 1; }
if printf '%s\n' "$tracked" | xargs grep -ln -e 'stumbles\.py' 2>/dev/null | grep -v '^tests/harness/row-11.5.sh$'; then
	echo "row 11.5: the repository still names the window scraper" >&2
	exit 1
fi

if printf '%s\n' "$tracked" | xargs grep -ln -e 'capture-pane' 2>/dev/null | grep -v -e '^tests/harness/row-9.4.sh$' -e '^tests/harness/row-11.5.sh$'; then
	echo "row 11.5: something still scrapes terminal windows" >&2
	exit 1
fi

python3 checks/usage.py --help >/dev/null || { echo "row 11.5: checks/usage.py does not start" >&2; exit 1; }

echo "PASS row 11.5: the usage log is the one source for failed commands; no window scraping remains"
