#!/bin/sh
# ${#@} and ${#*} on two positional parameters: dash counts the characters
# of the joined string ("one two": 7), bssh counts the parameters (2).
#
# bssh: 2 2
# sh:   7 7
set -- one two
echo "${#@}" "${#*}"
