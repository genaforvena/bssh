#!/bin/sh
# A while/until loop's exit status is the last command the loop body ran
# (or 0 when the body never ran). dash and bash --posix: `while c; do
# false; done` gives 1. bssh at HEAD 8bacb08 clears the status at the top
# of every iteration, so a body that ran once gives 0. `for` is right.
#
# bssh: while-false=0 until-false=0 while-mid=0
# sh:   while-false=1 until-false=1 while-mid=1
i=0
while [ $i -lt 1 ]; do i=1; false; done
echo "while-false=$?"
i=0
until [ $i -ge 1 ]; do i=1; false; done
echo "until-false=$?"
i=0
while [ $i -lt 2 ]; do i=$((i+1)); [ $i = 2 ] && false; done
echo "while-mid=$?"
