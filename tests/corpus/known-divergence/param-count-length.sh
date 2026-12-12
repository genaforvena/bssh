#!/bin/sh
# ${#@} and ${#*}: dash gives the length of the joined positional string,
# bssh the number of positional parameters (as bash does).
#
#   set -- a 'b c' ''; echo "${#@} ${#*}"
#   dash: 6 6   (the length of "a b c ")
#   bssh at HEAD ce128d7: 3 3   (the count)
#
# Measured 2026-12-12 at HEAD ce128d7 with dash 0.5.12.
set -- a 'b c' ''
echo "${#@} ${#*}"
set -- one two
echo "${#@} ${#*}"
