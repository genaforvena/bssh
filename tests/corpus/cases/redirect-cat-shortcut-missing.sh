#!/bin/sh
# A failed $(<file) says dash's line once and leaves the substitution's
# status at 2: bssh printed dash's line and then Go's own
# `open FILE: no such file or directory`, and reported status 0, so
# `x=$(<missing)` did not fail and errexit did not act. Fixed 2026-12-20
# (the CmdSubst handler in shellquirk/mvdan/interp/runner.go).
# stderr is folded into stdout, since run.sh compares stdout only; the path
# here is relative and the prefix (script: line:) is the same on both sides.
#
#   sh redirect-cat-shortcut-missing.sh
#   bssh net redirect-cat-shortcut-missing.sh
{ $(<nodir/f); } 2>&1; echo "alone rc=$?"
{ x=$(<nodir/f); } 2>&1; echo "assign rc=$? x=[$x]"
{ echo hi $(<nodir/f) tail; } 2>&1; echo "word rc=$?"
{ set -e; x=$(<nodir/f); echo after; } 2>&1; echo "errexit rc=$?"
