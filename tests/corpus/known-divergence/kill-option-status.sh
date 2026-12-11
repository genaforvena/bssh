#!/bin/sh
# kill option parsing: dash exits 2 ("Illegal option -N"/"Illegal option -n")
# for `-NOPE` and for `-n`; bssh now prints the same and exits 2 (checked at
# HEAD a03b4fd). The alpine container's busybox ash is the reference that
# still differs (it accepts `-n 9`), so this stays here, not in cases/.
#
#   sh kill-option-status.sh
#   bssh net kill-option-status.sh
#
# Found by breaker 2026-12-11 on 07bc3c5.
kill -NOPE 999999 2>/dev/null
echo "nope=$?"
kill -n 9 999999 2>/dev/null
echo "n9=$?"
