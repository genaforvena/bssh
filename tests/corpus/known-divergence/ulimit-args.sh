#!/bin/sh
# `ulimit` argument count and number: sh (dash) rejects a second operand
# with "too many arguments" and status 2, also when -a is given, and wraps
# 99999999999999999999 modulo 2^64 like its unchecked strtoull; bash --posix,
# the corpus reference, ignores the extra word and calls the huge number out
# of range. bssh now follows dash (TestUlimit), so this is a bash-only
# divergence, kept to reproduce it.
ulimit -a 5 >/dev/null 2>&1
echo "a-extra=$?"
ulimit -f 100 extra >/dev/null 2>&1
echo "f-extra=$?"
ulimit -f 99999999999999999999 >/dev/null 2>&1
echo "huge=$?"
