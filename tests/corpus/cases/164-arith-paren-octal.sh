#!/bin/sh
# A bad octal literal inside parentheses: dash reads `(`, then `08` as an
# invalid octal number and reports the missing `)`; the error is fatal and
# the rest of the script does not run. bssh words it the same at HEAD
# 51600ac (`expecting ')': " (08) "`, exit 2).
#
# Measured 2026-12-13 at HEAD 51600ac with dash 0.5.12.
echo $(( (08) )); echo "paren-octal rc=$?"
