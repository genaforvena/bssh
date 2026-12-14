#!/bin/sh
# Arithmetic that bash accepts and sh (dash) rejects: `**` (power). dash
# treats it as a syntax error and exits 2 with nothing on stdout; bssh (mvdan
# interp, bash rules) prints 1024. The design (rule 5) says bssh follows sh,
# so this stays a divergence until bssh rejects it or the reference is chosen.
# Re-measured 2026-12-14 at HEAD f2e32fe: the post-increment `x++` line now
# matches dash (both `expecting primary: "x++"`, exit 2), so it is gone from
# this script; `arith-dash-rejects.sh` keeps it as the running record.
echo $((2**10))
