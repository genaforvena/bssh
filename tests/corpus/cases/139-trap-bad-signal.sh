# A bad signal name in trap is not fatal: `trap: NAME: bad trap`, status 1,
# and the script keeps running. Same for a signal number that is not a
# signal (100): the message names the command word, not the number.
# The bad name is given with a command: a bare `trap NOSUCHSIG` is a usage
# error, exit 2, in `bash --posix` (dash and bssh keep going), and the case
# must also pass the sh-vs-bash sanity run. Measured 2026-12-12: dash,
# bash --posix and bssh all print `byname=1`, `bynumber=1`, `reset=1`, `after`.
trap "echo x" NOSUCHSIG; echo "byname=$?"
trap 100 X; echo "bynumber=$?"
trap - NOSUCHSIG; echo "reset=$?"
echo after
