#!/bin/sh
# A bad octal literal inside parentheses: dash reads `(`, then `08` as an
# invalid octal number and reports the missing `)`; the error is fatal and
# the rest of the script does not run. bssh words it the same at HEAD
# 51600ac (`expecting ')': " (08) "`, exit 2).
#
# Not portable as a cases/ entry: run.sh's second side is `bash --posix`
# when dash is the reference, and bash says `(08: value too great for base`
# with status 1 (measured 2026-12-13, bash 5.2, dash 0.5.12). Under bssh it
# matches dash (exit 2, same stdout): built bssh on the one-machine network,
# `bssh alpha.net FILE` gave exit 2.
echo $(( (08) )); echo "paren-octal rc=$?"
