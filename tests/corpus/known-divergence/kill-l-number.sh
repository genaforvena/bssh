#!/bin/sh
# kill -l with a number prints the signal's name in sh, including the
# 128+n form of a signal death. bssh knows only the eight signals in
# signalNames, so 143 (128+TERM) is "invalid signal specification" and it
# exits 1. Found by breaker 2026-12-11 at c3274f2.
kill -l 1
kill -l 9
kill -l 143
echo "rc=$?"
