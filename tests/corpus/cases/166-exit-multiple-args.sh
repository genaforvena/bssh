#!/bin/sh
# `exit` with more than one argument: sh (dash) and ash read only the first,
# silently, and so does bssh; bash --posix refuses with `too many arguments`
# but still exits 1 at the end of the script, so the status and stdout agree.
# `exit abc 2` is `Illegal number` (2) everywhere.
#
# Measured 2026-12-13 under bssh at 7332bcc against dash and bash --posix.
echo a; exit 1 2; echo b
