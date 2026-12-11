#!/bin/sh
# ${x:?} and ${x:?msg} on an unset or null x: dash exits 2 and says
# "x: parameter not set or null" (or the custom msg); bssh exits 1 and,
# without a msg, prints only "x: " with no explanation.
# Found by breaker 2026-12-11 at cc20b94.
x=
echo "${x:?}"
echo after
