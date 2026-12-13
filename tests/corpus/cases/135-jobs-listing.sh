# The jobs listing, normalized: every job once by number with its state
# (Running or Done(n)). Which end is newest, where the + / - marks sit and
# the command text differ between dash and bash --posix, so only the set is
# compared here; the exact dash format is pinned in
# TestJobsListingMatchesDash. A finished job is listed once then forgotten.
norm() {
	jobs > jobs.out
	sed -n 's/^\[\([0-9]*\)\][^A-Za-z]*\(Running\|Done([0-9]*)\).*/\1 \2/p' jobs.out | sort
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
