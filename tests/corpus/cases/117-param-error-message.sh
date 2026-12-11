#!/bin/sh
# ${x:?} and ${x:?msg} on a null x: the error is fatal and says why. Run in
# a subshell so the script still finishes with 0, and drop stderr, since
# the wording differs (dash "x: parameter not set or null", bssh and ash
# the same, bash --posix "x: parameter null or not set"). The wording and
# the exit 2 are pinned in TestParamErrorSaysWhy and TestFatalErrorsExit
# (internal/session/fatal_test.go).
x=
( echo "${x:?}"; echo after ) 2>/dev/null
echo "null done"
x=
( echo "${x:?custom msg}"; echo after ) 2>/dev/null
echo "custom done"
