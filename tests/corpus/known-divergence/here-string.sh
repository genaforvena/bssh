#!/bin/sh
# `<<<` (here-string) is a bash extension: dash and ash reject it as a
# syntax error and run nothing; bssh accepts it and feeds the word plus a
# newline to the command. Under design rule 5 (bssh follows sh) this is a
# divergence until bssh rejects it.
# Found by breaker 2026-12-12 at 938f90e.
#
# bssh: hi (exit 0)
# dash 0.5.13.5 and busybox ash 1.38: Syntax error: redirection unexpected, exit 2
# bash --posix: hi (exit 0)
cat <<< hi
