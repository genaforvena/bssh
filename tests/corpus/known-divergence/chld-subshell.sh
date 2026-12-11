#!/bin/sh
# A CHLD trap fires for the child a subshell ran too: sh prints c-5 for
# (exit 5) and c-4 for x=$(exit 4), before the next statement. bssh prints
# neither: a foreground child is recorded only for a real program, and a
# subshell's child record never reaches the parent (Runner has no parent
# link, and exitSubshell is shared with background subshells).
trap 'echo c-$?' CHLD
(exit 5)
echo after-sub
x=$(exit 4)
echo after-cmdsub
