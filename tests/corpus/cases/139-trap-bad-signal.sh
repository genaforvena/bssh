# A bad signal name in trap is not fatal: `trap: NAME: bad trap`, status 1,
# and the script keeps running. Same for a signal number that is not a
# signal (100): the message names the command word, not the number.
trap NOSUCHSIG; echo "byname=$?"
trap 100 X; echo "bynumber=$?"
trap - NOSUCHSIG; echo "reset=$?"
echo after
