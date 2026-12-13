# The jobs listing, normalized: one line per job with only its state
# (Running or Done(n)), sorted. Job numbers are reused once a shell reaps a
# killed job, and dash reaps at a different moment than bash --posix, so the
# numbers themselves are not portable; which end is newest, where the + / -
# marks sit and the command text also differ. The exact dash format is pinned
# in TestJobsListingMatchesDash. A finished job is listed once then forgotten.
norm() {
	jobs > jobs.out
	sed -n 's/^\[[0-9]*\][^A-Za-z]*\(Running\|Done([0-9]*)\).*/\1/p' jobs.out | sort
}
sleep 5 &
norm
kill $!
wait
sleep 5 &
p1=$!
sleep 5 &
p2=$!
sleep 5 &
p3=$!
norm
kill $p1 $p2 $p3
wait
false &
sleep 5 &
p2=$!
sleep 0.3
norm
kill $p2
wait
(exit 3) &
sleep 0.3
norm
wait
rm -f jobs.out
