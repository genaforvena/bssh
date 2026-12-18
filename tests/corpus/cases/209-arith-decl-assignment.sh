#!/bin/sh
# An expansion error in a declaration assignment (export, readonly, local)
# ends the script with status 2, as dash does, and none of it runs after:
# the same for a $(( )) error, a ${x?} and a nounset one. bssh kept 1 for it.
export y=$(( 1/0 ))
echo after
