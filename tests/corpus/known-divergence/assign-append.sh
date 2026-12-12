#!/bin/sh
# `x+=a` is a bash extension: sh (dash) reads it as the command `x+=a`
# ("not found", status 127) and leaves x alone; bssh appends and x becomes
# ':a'. Same class as arith-bash-extensions.sh under design rule 5.
#
# bssh: [:a] st=0
# sh:   [:]  st=127 (x+=a: not found)
x=:
x+=a
echo "[$x]" "st=$?"
