#!/bin/sh
# `set -v` (verbose) echoes each line sh reads to stderr, from the line
# after the one that turned it on until the line that turns it off. bssh
# used to accept it and echo nothing. run.sh compares stdout and exit
# status only, so the echo itself is checked by TestSetVerboseEchoesLines
# in internal/session and by the bssh --bssh run.
echo before
set -v
echo verbose
set +v
echo after
