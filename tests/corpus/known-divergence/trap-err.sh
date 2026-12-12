#!/bin/sh
# ERR is a bash trap pseudo-signal: dash has no ERR trap and rejects it
# (`trap: ERR: bad trap`, status 1), so `false` runs no trap; bssh accepts
# `trap ... ERR` and runs it when a command fails. Under design rule 5 (bssh
# follows sh) this is a divergence until bssh rejects ERR or the reference is
# chosen. Same class as bash-syntax.sh.
#
# bssh: set=0 / err-trap / after=1
# sh:   set=1 / after=1
trap 'echo err-trap' ERR 2>/dev/null; echo "set=$?"
false; echo "after=$?"
