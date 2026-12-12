#!/bin/sh
# A variable that is not a number at all: dash says `Illegal number: abc`
# and exits 2; bssh treats it as 0 and carries on (status 0). With a word
# the parser cannot evaluate it is fatal in both (`$((abc))` -- undefined
# names are 0 in both shells), so only the variable path differs.
#
# bssh: 0 st=0
# sh:   (Illegal number: abc, exit 2)
x=abc
echo $((x)); echo "st=$?"
