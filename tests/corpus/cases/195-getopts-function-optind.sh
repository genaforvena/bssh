#!/bin/sh
# getopts inside a function: POSIX makes OPTIND local to a function call, so
# dash starts the call's getopts at OPTIND=1 (finds nothing, opt=?) and the
# caller's OPTIND stays 2 afterwards.
#
# Promoted from known-divergence 2026-12-15 after the getopts rework: bssh now
# matches dash 0.5.12 (host) and 0.5.13.5 (alpine container) on every line.
# bash --posix differs on the line after the call (`after=a:2`: its OPTIND is
# not restored from the function), hence .no-sanity.
f() { getopts a opt; echo "in-f=$opt:$OPTIND"; }
set -- -a x
getopts a o; echo "top=$o:$OPTIND"
f
getopts a o; echo "after=$o:$OPTIND"
