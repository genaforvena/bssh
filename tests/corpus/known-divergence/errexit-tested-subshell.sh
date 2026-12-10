#!/bin/sh
# POSIX: `set -e` is ignored in a compound command that is not the last in an
# AND-OR list. sh (dash, bash --posix) prints "unreachable" here; bssh stops at
# `false` and prints "tested: 1".
( set -e; echo one; false; echo unreachable ) || echo "tested: $?"
