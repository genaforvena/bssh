# A trap on a signal other than EXIT: it is accepted, and it runs when the
# signal arrives.
trap 'echo got-term' TERM
trap 'echo got-int' INT
kill -TERM $$
echo after-term
kill -INT $$
echo after-int
echo end
