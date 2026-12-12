#!/bin/sh
# `exec N>&2` (or `N>&1`) duplicates stderr (stdout) onto descriptor N, and a
# write through N lands there.
#
#   sh fd-dup-to-std.sh
#   bssh net fd-dup-to-std.sh
#
# bssh: `unhandled >& arg: "2"`, then `unhandled >& arg: "4"`, st=1
# sh:   err-4 on stderr, st=0
#
# Found by breaker 2026-12-12 running tests/corpus/cases/98-fd-edges against
# 21b8598 with dash 0.5.12: that case duplicates 2 onto 4 on line 6 and only
# stays green because the rest of its output still matches.
exec 4>&2
echo err-4 >&4
echo "st=$?"
