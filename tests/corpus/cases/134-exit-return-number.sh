#!/bin/sh
# exit and return take a decimal status only: a non-number is "Illegal
# number" and fatal (2), 300 wraps to 44, and blanks around a number are
# allowed. A sign and a value past the int32 range are only for dash, ash
# and bssh: bash --posix (the corpus sanity shell) takes `exit +1` and wraps
# `exit -1` to 255, so they are pinned in internal/session/fatal_test.go
# (TestExitReturnNumber) instead, where dash is the reference. bssh used to
# take any strconv.Atoi form.
( exit 1x; echo after ) 2>/dev/null
echo "exit-non-number done"
( exit ""; echo after ) 2>/dev/null
echo "exit-empty done"
( exit 300 )
echo "exit-300 rc=$?"
( f() { return 300; }; f )
echo "return-300 rc=$?"
( exit ' 7 ' )
echo "exit-blanks rc=$?"
