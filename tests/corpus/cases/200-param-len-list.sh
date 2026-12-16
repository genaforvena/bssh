#!/bin/sh
# ${#@} and ${#*}: sh counts the runes of the positional parameters joined by
# the first IFS character (`set -- one two` is 7), not the number of
# parameters. bssh gave 2 like bash (known-divergence/param-len-at.sh and
# param-count-length.sh, now here).
set -- one two
echo "${#@}" "${#*}"
IFS=:
echo "${#@}" "${#*}"
IFS=
echo "${#@}" "${#*}"
unset IFS
set -- a 'b c' ''
echo "${#@}" "${#*}"
set -- ''
echo "${#@}" "${#*}"
# A single element is still its own length.
set -- ab c
echo "${#1} ${#2}"
