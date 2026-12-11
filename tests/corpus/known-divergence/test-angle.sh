#!/bin/sh
# `[`/`test` string comparison with \< and \>: dash compares the operands
# lexically; bssh says "not a valid test operator: `<`" and exits 2.
# The classic test parser only knows the -lt/-gt numeric forms and `=`,
# so the `<`/`>` operators of POSIX are missing. Found by breaker 2026-12-11
# at d35b559.
[ a \< b ] && echo lt
[ b \> a ] && echo gt
test a \< c && echo test-lt
