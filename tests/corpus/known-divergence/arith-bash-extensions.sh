#!/bin/sh
# Arithmetic that bash accepts and sh (dash) rejects: `**` (power) and the
# post-increment `x++`. dash treats both as a syntax error and exits 2 with
# nothing on stdout; bssh (mvdan interp, bash rules) prints 1024 and `5 6`.
# The design (rule 5) says bssh follows sh, so these stay divergences until
# bssh rejects them or the reference is chosen.
echo $((2**10))
x=5
echo $((x++)) $x
