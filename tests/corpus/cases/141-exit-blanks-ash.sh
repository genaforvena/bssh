#!/bin/sh
# `exit ' 7 '`: busybox ash, the sh in the alpine test container and the
# row 2.1 reference, rejects blanks around the number ("Illegal number", 2);
# dash 0.5.12, bash and bssh trim them and exit 7. The rest of this script
# matches both: a non-number is "Illegal number" and fatal (2), 300 wraps to
# 44, and return wraps the same way. A sign and a value past the int32 range
# are pinned in internal/session/fatal_test.go (TestExitReturnNumber), where
# dash is the reference and bash --posix is not (it takes `exit +1` and wraps
# `exit -1` to 255).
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
