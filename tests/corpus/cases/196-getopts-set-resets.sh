#!/bin/sh
# getopts: `set --` restarts the scan at the first word.
#
# Promoted from known-divergence 2026-12-15 after the getopts rework: bssh now
# matches dash 0.5.12 (host) and 0.5.13.5 (alpine container) on every line.
# bash --posix differs on K2 and K5 (it keeps the old in-word position across
# `set --`), hence .no-sanity.
set -- -a x
getopts a o; echo "K1 o=$o OPTIND=$OPTIND"
set -- -b y
getopts b o; echo "K2 o=$o OPTIND=$OPTIND"
set -- -e -f
getopts ef o; echo "K5 o=$o OPTIND=$OPTIND"
