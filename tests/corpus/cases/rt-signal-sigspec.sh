#!/bin/sh
# A real-time signal is named only as `kill -l` names it: RTMIN, RTMAX,
# RTMIN+n below the middle and RTMAX-n above it, any case, with no leading
# zero and no zero offset. dash looks the name up in its table, so
# RTMIN+0, RTMAX-15 and RTMIN+16 are bad; bssh accepted RTMAX-n for the
# trap but computed it wrongly in some paths and never for kill. Numbers
# up to 64 are always fine.
#
# No-sanity: bash has a different real-time range (RTMIN+16 and RTMIN+0
# are legal there), so the bash --posix reference disagrees on purpose.
trap ':' RTMIN; echo a=$?
trap ':' RTMAX; echo b=$?
trap ':' RTMIN+1; echo c=$?
trap ':' RTMIN+15; echo d=$?
trap ':' RTMIN+16; echo e=$?
trap ':' RTMAX-1; echo f=$?
trap ':' rtmax-14; echo g=$?
trap ':' RTMAX-15; echo h=$?
trap ':' RTMIN+0; echo i=$?
trap ':' RTMAX-0; echo j=$?
kill -s RTMAX-1 999999; echo k=$?
kill -RTMIN+1 999999; echo l=$?
kill -s RTMIN+0 999999; echo m=$?
kill -l 34; kill -l 50; kill -l 64
