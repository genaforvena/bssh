#!/bin/sh
# OPTIND edges: dash treats OPTIND as an ordinary number variable here,
# bssh errors out.
#
#   f() { local OPTIND; echo ok; }; f
#   dash: ok (a bare `local` makes it local, no value read)
#   bssh: NAME: 17: local: Illegal number:   (status 2, script ends)
#
#   OPTIND=1x
#   dash: NAME: 1: Illegal number: 1x  (status 2, script ends)
#   bssh: NAME: 19: Illegal number: 1x  (status 2)
#
#   readonly OPTIND; OPTIND=2
#   both: NAME: 1: OPTIND: is read only, status 2 (agreed, not a divergence)
#
# Measured 2026-12-16 with dash 0.5.12 and bssh f5f59b0 on alpha.net.
f() { local OPTIND; echo "bare ok"; }
f
OPTIND=1x
echo "not reached"
