#!/bin/sh
# Three-argument [ and test where the middle word is "=" or "!=" and the
# first word is "!" or a unary operator (-n, -z): sh reads the first word as
# an operand of the operator, bssh reads it as an operator and complains
# about the middle word.
#
#   dash: [ ! = x ] is a string compare ("!" = "x" is false, 1);
#         bssh: "[: =: unexpected operator", 2.
#   dash: [ -n = x ] is "-n" = "x" (false, 1);
#         bssh: "[: =: unexpected operator", 2.
#   dash: [ ! -a x ] is a syntax error ("[: -a: unexpected operator", 2);
#         bssh: runs it and returns 0.
#
# bssh matches dash on [ x == x ] (2) since ea440df.
#
#   sh test-negate-operand.sh
#   bssh net test-negate-operand.sh
[ ! = x ]
echo "not-eq-x: $?"
[ ! = ]
echo "not-eq: $?"
[ ! != x ]
echo "not-ne-x: $?"
[ -n = x ]
echo "n-eq-x: $?"
[ -n != x ]
echo "n-ne-x: $?"
[ -z = ]
echo "z-eq: $?"
[ ! -a x ]
echo "not-and-x: $?"
[ ! -o ]
echo "not-or: $?"
