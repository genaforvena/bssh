#!/bin/sh
# [ and test compare strings with the escaped < and > (POSIX): [ a \< b ]
# is true. bssh used to fail with "not a valid test operator" and status 2.
[ a \< b ] && echo lt
[ b \> a ] && echo gt
test a \< c && echo test-lt
