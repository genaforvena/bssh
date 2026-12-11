#!/bin/sh
# `command -V` describes a command like `type`, and `command -v` prints
# where it is: bssh used to reject -V as an invalid option.
command -V echo
echo "rc=$?"
command -v echo
echo "rc=$?"
# -V and -v know the shell's own words too: a keyword is named before any
# builtin or path, -V says when a builtin is special, and -v prints just the
# name. A missing name is pinned in Go tests instead: sh prints on stdout
# and exits 127, bash prints on stderr and exits 1. time is left out on
# purpose: sh runs /usr/bin/time while bssh treats
# it as a keyword (see known-divergence/time-keyword.sh).
command -V if
echo "rc=$?"
command -v if
echo "rc=$?"
command -V !
echo "rc=$?"
command -V {
echo "rc=$?"
command -V set
echo "rc=$?"
command -V trap
echo "rc=$?"
command -V cd
echo "rc=$?"
command -v set
echo "rc=$?"
