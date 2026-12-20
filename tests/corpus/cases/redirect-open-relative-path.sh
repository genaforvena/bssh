#!/bin/sh
# A redirect open that fails names its path as typed, relative or not: dash
# prints `cannot create nodir/f: Directory nonexistent`, and bssh printed the
# path joined with the shell's directory (an absolute path, different in each
# run's directory). Fixed 2026-12-20 in `Runner.open`
# (shellquirk/mvdan/interp/runner.go), which keeps the typed path in the
# message. stderr is folded into stdout, since run.sh compares stdout only.
#
#   sh redirect-open-relative-path.sh
#   bssh net redirect-open-relative-path.sh
mkdir d
: > d/file
{ echo x > nodir/f; } 2>&1; echo "out-relative rc=$?"
{ cat < nodir/f; } 2>&1; echo "in-relative rc=$?"
{ echo x > d/file/x; } 2>&1; echo "out-enotdir rc=$?"
{ cat < d/file/x; } 2>&1; echo "in-enotdir rc=$?"
