#!/bin/sh
# `ulimit` argument count: sh (dash) rejects a leftover argument with
# "too many arguments" and status 2, also when -a is given; bssh prints
# every limit with -a and exits 0, ignoring the extra word.
# The huge value is the other half: dash accepts 99999999999999999999
# silently, bssh says "bad number" with status 2.
ulimit -a 5 >/dev/null 2>&1
echo "a-extra=$?"
ulimit -f 100 extra >/dev/null 2>&1
echo "f-extra=$?"
ulimit -f 99999999999999999999 >/dev/null 2>&1
echo "huge=$?"
