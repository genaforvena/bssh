#!/bin/sh
# `exec N>&2` (or `N>&1`) duplicates stderr (stdout) onto descriptor N, and a
# write through N lands there.
#
#   sh fd-dup-to-std.sh
#   bssh net fd-dup-to-std.sh
#
# bssh: err-4 is missing; `4: Bad file descriptor`, st=2
# sh:   err-4 on stderr, st=0
#
# Re-measured 2026-12-12 at HEAD: `exec 4>&2` itself is accepted now, but the
# write through 4 fails (the descriptor is not really open on stderr).
#
# Found by breaker 2026-12-12 running tests/corpus/cases/98-fd-edges against
# 21b8598 with dash 0.5.12: that case duplicates 2 onto 4 on line 6 and only
# stays green because the rest of its output still matches.
exec 4>&2
echo err-4 >&4
echo "st=$?"
