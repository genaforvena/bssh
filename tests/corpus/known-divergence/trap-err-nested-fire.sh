#!/bin/sh
# An ERR trap fires once per failed command in bash; bssh fires it again for
# every enclosing statement that keeps the same failing status. dash has no
# ERR trap (`trap: ERR: bad trap`), so the reference here is `bash --posix`,
# which bssh follows for ERR (see trap-err.sh). Design rule 5 aims bssh at sh.
#
# bash: fires=1 (one `false` inside f)
# bssh: fires=3 -- f's body, the call, and the top-level statement
n=0
trap 'n=$((n+1)); echo "err #$n"' ERR
f() { false; }
f
echo "fires=$n"
