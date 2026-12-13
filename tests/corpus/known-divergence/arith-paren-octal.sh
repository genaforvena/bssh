#!/bin/sh
# A bad octal literal inside parentheses: both shells call it an arithmetic
# error and exit 2, but they pick different words.
#
#   $(( (08) ))  dash: arithmetic expression: expecting ')': " (08) "
#                bssh: arithmetic expression: expecting EOF: " (08) "
#
# dash reads `(`, then `08` as an invalid octal number and reports the
# missing `)`. bssh reads `08` as an unfinished number and reports the end
# of the expression. The error is fatal in both: the rest of the script
# does not run.
#
# Measured 2026-12-13 at HEAD 365c804 with dash 0.5.12.
echo $(( (08) )); echo "paren-octal rc=$?"
