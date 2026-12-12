#!/bin/sh
# getopts and `--`: after `--` every word is an operand. sh (dash), busybox
# ash and bash --posix all end the option scan at `--` and leave OPTIND
# pointing past it, so `shift $((OPTIND-1)); echo "$*"` gives `-b`. bssh
# consumes `-a`, then treats the `--` as one more word to skip: it stops the
# scan but leaves OPTIND on the `--`, so the remaining words are `-- -b`.
#
#   sh getopts-dashdash.sh
#   bssh net getopts-dashdash.sh
#
# Measured 2026-12-12 on 4e53cc9. Related: getopts-status.sh (OPTIND in a
# joined group) and getopts-function-optind.sh (OPTIND in a function).
set -- -a -- -b
while getopts "ab" o; do echo "o=$o"; done
shift $((OPTIND - 1))
echo "rest=$*"
