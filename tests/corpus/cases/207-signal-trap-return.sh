# A `return` in a signal trap ends the shell with its status, as `exit`
# does; the rest of the trap body and the script do not run. bssh used to
# continue the body and the script.
trap "return 5; echo after-return" USR1
kill -USR1 $$
echo after-kill
