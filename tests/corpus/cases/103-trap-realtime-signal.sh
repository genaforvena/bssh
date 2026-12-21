# A trap on a real-time signal is accepted and runs when the signal arrives,
# like any other trapped signal: RTMIN, RTMAX and their numbers.
trap 'echo got-rtmin' RTMIN
kill -s RTMIN $$
echo after-rtmin
trap 'echo got-rtmax' RTMAX
kill -s RTMAX $$
echo after-rtmax
trap 'echo got-40' 40
kill -s 40 $$
echo after-40
