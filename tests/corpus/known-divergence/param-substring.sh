#!/bin/sh
# `${x:2}` substring expansion is a bash extension: sh (dash) is a syntax
# error, exit 2, nothing on stdout. bssh (mvdan interp, bash rules) expands
# it: `cdef`, `ef`, `cde`, `b c`. dash prints nothing and exits 2 (Bad
# substitution). Design rule 5 says bssh follows sh, so this is a
# divergence until bssh rejects it or the reference is chosen.
x=abcdef
echo ${x:2}
echo ${x: -2}
echo ${x:2:3}
set -- a b c
echo ${@:2}
