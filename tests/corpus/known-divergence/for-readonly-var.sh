#!/bin/sh
# A `for` variable that is readonly: assigning the loop word fails in every
# reference shell and ends the script (dash and busybox ash: `x: is read
# only`, exit 2; bash --posix: `x: readonly variable`, exit 1). bssh prints
# the same message but keeps going: the loop body is skipped, `after` runs
# and the script exits 0.
#
#   sh for-readonly-var.sh
#   bssh net for-readonly-var.sh
#
# Measured 2026-12-12 on 8837302.
readonly x
for x in a; do echo in; done
echo after
