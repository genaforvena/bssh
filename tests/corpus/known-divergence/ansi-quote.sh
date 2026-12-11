#!/bin/sh
# `$'...'` ANSI-C quoting is a bash extension: POSIX `sh` has none of it. bssh
# expands the escape itself. dash and busybox ash keep `$'...'` literal, so
# their echo turns the backslash-t into a tab and `echo $'\t|'` shows the same
# bytes by accident; printf shows the difference. Measured 2026-12-11 (bssh
# bb08e0c): `printf '%s\n' $'\t|'` prints a tab in bssh, and the literal text
# `$\t|` in dash 0.5.12 on the host -- dash 0.5.13.5 and busybox ash 1.38 in
# the alpine container print a tab instead. Compare with printf, not echo.
printf '%s\n' $'\t|'
