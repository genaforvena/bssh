#!/bin/sh
# Bash-only syntax that bssh accepts and dash rejects.
#
# bssh at HEAD 6bcb34c accepts all of them: `exec {fd}>/dev/null` (a named
# fd; bssh says "unsupported redirect fd", status 1), `mapfile a < file`,
# the brace range `{1..3}` expanding to `1 2 3`, and `select o in a; do
# break; done` (dash: `Syntax error: "do" unexpected`).
#
# dash treats {fd} as a command name (`exec: {fd}: not found`, status 127)
# and stops the script there, so run each line alone under dash:
#   dash -c 'mapfile a < /etc/hostname; echo $?'   -> 127 not found
#   dash -c 'echo {1..3}'                          -> {1..3}
#
# Measured 2026-12-12 at HEAD 6bcb34c with dash 0.5.12.
exec {fd}>/dev/null; echo "brace-fd=$? fd=$fd"
mapfile a < /etc/hostname; echo "mapfile=$?"
echo {1..3}
echo a{1..3}
select o in a; do break; done; echo "select=$?"
