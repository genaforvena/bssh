#!/bin/sh
# The `set -x` trace lines. sh (dash) prints the words as they were expanded,
# unquoted (`+ echo a b c` for `echo "a b" c`), traces nothing for the
# `for`/`case` keywords themselves, and traces `export V=1`. bssh (mvdan
# interp) keeps the quoting (`+ echo 'a b' c`), traces the loop header
# before every iteration (`+ for i in 1 2`) and the `case` line, and does not
# trace `export`. bash --posix traces like dash for these, with its own
# quoting of the loop words. A pipeline is traced left to right by dash
# (`+ true` then `+ false`) and right to left by bssh (re-measured at HEAD
# 52ed175: `+ false` then `+ true`).
#
#   sh xtrace-format.sh 2>&1
#   bssh net xtrace-format.sh 2>&1
#
# Measured 2026-12-12 on 4e53cc9. The trace goes to stderr; both streams are
# shown here. The path of the script is not printed (the trace of a function
# call is just its name).
set -x
echo "a b" c
for i in 1 2; do echo $i; done
case x in x) echo m;; esac
export V=1
true | false
set +x
