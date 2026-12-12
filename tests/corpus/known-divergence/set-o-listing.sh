#!/bin/sh
# `set -o` with no option name: dash prints a "Current option settings"
# header and its fixed list in its own order (errexit, noglob, ... debug,
# one per line, space padded); bssh prints name<TAB>state lines in its own
# set, without the header, and adds pipefail (dash has no pipefail).
# Same class as set-listing.sh: the bare `set` listing.
#
#   sh set-o-listing.sh
#   bssh net set-o-listing.sh
#
# Measured 2026-12-12 on 1285eee with dash 0.5.12. Found by breaker.
set -o
