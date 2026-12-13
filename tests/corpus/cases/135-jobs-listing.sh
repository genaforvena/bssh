# The jobs listing: newest first, + on the newest and - on the next, the
# state padded to 33 columns, no command text, and a finished job listed
# once then forgotten (which shifts the marks up).
sleep 5 &
jobs > jobs.out
sed 's/  */ /g' jobs.out
kill $!
wait
sleep 5 &
sleep 5 &
sleep 5 &
jobs > jobs.out
sed 's/  */ /g' jobs.out
kill $! %2
wait
false &
sleep 5 &
sleep 0.2
jobs > jobs.out
sed 's/  */ /g' jobs.out
kill %2
wait
(exit 3) &
sleep 0.2
jobs > jobs.out
sed 's/  */ /g' jobs.out
wait
rm -f jobs.out
