#!/bin/sh
# set -u wording for an unset parameter.
#
# Both exit 2, but bssh at HEAD 29aa991 says bash's "x: unbound variable"
# with no script name or line, where dash says
# "/tmp/set-u-wording.sh: 2: x: parameter not set" (it names the parameter
# and says whether it was unset or null, like ${x?}). ${x:?} already matches
# dash in bssh; a plain $x under set -u does not.
set -u
x=
echo "${x}"
echo "${nope:?}"
echo "$nope"
