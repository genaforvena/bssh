#!/bin/sh
# getopts and `--`: after `--` every word is an operand. sh (dash), busybox
# ash and bash --posix all end the option scan at `--` and leave OPTIND
# pointing past it, so `shift $((OPTIND-1)); echo "$*"` gives `-b`. bssh at
# HEAD a47a3e5 stopped the scan but left OPTIND on the `--`, so the rest was
# `-- -b`.
#
#   sh 157-getopts-dashdash.sh
#   bssh net 157-getopts-dashdash.sh
set -- -a -- -b
while getopts "ab" o; do echo "o=$o"; done
echo "OPTIND=$OPTIND"
shift $((OPTIND - 1))
echo "rest=$*"
