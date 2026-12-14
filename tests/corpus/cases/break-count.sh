#!/bin/sh
# break/continue count: bssh now matches dash and busybox ash, but
# bash --posix (run.sh's default reference) does not, so this cannot be
# a cases/ entry.
#
#   dash, ash, bssh: break 1 2 breaks once (only the first operand counts);
#                    break 0 / break x is "Illegal number", fatal with 2;
#                    outside a loop a valid count is a silent no-op.
#   bash --posix:    break 1 2 is "too many arguments" (not fatal, line
#                    dropped), break 0 is dropped with status 0, break x is
#                    128.
#
# Measured 2026-12-11. Compare with: sh break-count.sh, then
# bssh net break-count.sh.
for a in 1 2; do break 1 2; echo never; done
echo "break-two: $?"
( for a in 1 2; do break 0; done ) 2>/dev/null
echo "break-zero: $?"
( for a in 1 2; do continue -1; done ) 2>/dev/null
echo "continue-neg: $?"
( for a in 1 2; do break x; done ) 2>/dev/null
echo "break-x: $?"
echo before
break
echo "bare after: $?"
