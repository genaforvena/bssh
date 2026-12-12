#!/bin/sh
# `set` with no arguments: dash prints every shell variable as a
# NAME='value' assignment (and every function), so the output can be
# re-read with `.`; bssh prints nothing (listDecls returns early for
# `set`, a TODO in runner.go). Same -- no listing for a bare `declare`.
#
#   sh set-listing.sh
#   bssh net set-listing.sh
#
# Measured 2026-12-12 on bd11da5 with dash 0.5.12: dash lists IFS, OPTIND,
# PATH, PPID, PS1..PS4, PWD and v; bssh prints nothing.
# Found by breaker 2026-12-12.
v=1
set
