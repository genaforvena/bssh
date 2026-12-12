#!/bin/sh
# export/readonly/unset accept an array-element name that sh rejects:
# `export a[1]=2` and `readonly a[1]=2` succeed (status 0) in bssh at HEAD,
# creating a variable literally named `a[1]`, while dash, busybox ash and
# bash --posix all reject it (`bad variable name` / `not a valid identifier`,
# status 2 in dash/ash, 1 in bash). `unset "x[1]"` on a plain x: bssh says
# `x: not an array variable` (status 1); dash/ash say `bad variable name`
# (status 2); bash agrees with bssh's wording and status.
#
#   sh export-array-name.sh
#   bssh net export-array-name.sh
#
# Measured 2026-12-12 on 8837302.
export a[1]=2; echo "export=$?"
readonly b[1]=2; echo "readonly=$?"
x=1; unset "x[1]"; echo "unset=$?"
