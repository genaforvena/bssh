#!/bin/sh
# set -u expansion error with a redirect on the failing command: dash
# writes `nonexist: parameter not set` to the shell's original stderr and
# ignores `2>&1` on that command; bssh honors the redirect and writes it
# to stdout.
#
# bssh: (message on stdout, stderr empty)
# sh:   (message on stderr, stdout empty; status 2 both)
set -u
echo "$nonexist" 2>&1
