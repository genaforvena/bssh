#!/bin/sh
# A comma arithmetic expression is a parse error in dash, even inside a
# subshell, and the subshell's status is 2; bssh evaluates the comma and the
# subshell succeeds.
#
# bash --posix agrees with bssh (it has a comma operator), so this is not
# portable against run.sh's default reference: it stays here until bssh
# rejects the comma outside parentheses as dash does.
#
#   sh arith-comma-subshell.sh
#   bssh net arith-comma-subshell.sh
#
# bssh: 2 rc1=0; 2 rc2=0; 4 rc3=0 (the comma is evaluated)
# sh:   rc1=2; rc2=2; rc3=2, nothing printed (stderr: expecting EOF /
#       expecting ')' / expecting EOF)
#
# Each arithmetic error is fatal to its subshell only, so the script goes on.
# Measured 2026-12-13 at HEAD 73f63ee with dash 0.5.12.
( echo $(( 1 , 2 )) ); echo "rc1=$?"
( echo $(( (1 , 2) )) ); echo "rc2=$?"
( echo $(( x = 3, x + 1 )) ); echo "rc3=$?"
