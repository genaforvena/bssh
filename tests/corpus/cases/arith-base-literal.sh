#!/bin/sh
# BASE#DIGITS arithmetic literals (2#101, 16#ff) are a bash/ksh extension:
# dash has none. It reads `2#101` as the number 2 followed by the junk
# `#101` and stops with `arithmetic expression: expecting EOF: " 2#101 "`,
# exit 2, nothing on stdout. Each expansion runs in its own subshell so the
# script reaches the rest; the last line shows the status.
#
#   sh arith-base-literal.sh   -> four errors, done 2
#
# Measured with dash 0.5.12 (host) and 0.5.13.5 (alpine), which agree.
# In a variable's value (`x="2#101"; echo $((x))`) both shells say
# `Illegal number: 2#101` instead, as the value must be a number.
( echo $(( 2#101 )) )
( echo $(( 16#ff )) )
( echo $(( 36#z )) )
( echo $(( 64#@_ )) )
echo done $?
