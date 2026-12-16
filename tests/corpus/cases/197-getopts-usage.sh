#!/bin/sh
# getopts with fewer than two operands: dash 0.5.12 prints
# `getopts: Usage: getopts optstring var [arg...]` and gives status 2 for that
# command without ending the script. bssh said bash's wording
# (`getopts: usage: getopts optstring name [arg ...]`) before b9ceda9.
#
# bash --posix prints bash's own wording, hence .no-sanity.
getopts; echo after=$?
getopts a; echo after=$?
set -- -a
getopts a o; echo "o=$o OPTIND=$OPTIND"
getopts; echo "after-scan=$? OPTIND=$OPTIND"
