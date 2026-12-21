#!/bin/sh
# A real-time signal is named only as `kill -l` names it: RTMIN, RTMAX,
# RTMIN+n below the middle and RTMAX-n above it, any case, with no leading
# zero and no zero offset. dash looks the name up in its table, so
# RTMIN+0 and RTMAX-0 are bad; bssh accepted RTMAX-n for the trap but
# computed it wrongly in some paths and never for kill. Numbers up to 64
# are always fine.
#
# Only offsets that are named on every C library are here: where the range
# turns over depends on SIGRTMIN (34 on glibc x86_64, 35 on musl), so the
# middle of the range and kill -l of a real-time number are not pinned
# (119-kill-l says so too).
#
# No-sanity: bash has a different real-time range (RTMIN+0 and RTMIN+16
# are legal there), so the bash --posix reference disagrees on purpose.
trap ':' RTMIN; echo a=$?
trap ':' RTMAX; echo b=$?
trap ':' RTMIN+1; echo c=$?
trap ':' RTMAX-1; echo d=$?
trap ':' rtmax-1; echo e=$?
trap ':' RTMIN+0; echo f=$?
trap ':' RTMAX-0; echo g=$?
kill -s RTMAX-1 999999; echo h=$?
kill -RTMIN+1 999999; echo i=$?
kill -s RTMIN+0 999999; echo j=$?
