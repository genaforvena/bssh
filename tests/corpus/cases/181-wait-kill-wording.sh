#!/bin/sh
# `wait` with a word that is not a number, and `kill %%` with no job.
#
# dash:
#   FILE: 1: wait: Illegal number: abc          status 2
#   FILE: 1: kill: No current job                status 2
# bssh matches dash here (re-measured 2026-12-14; before 585ca9c it said
# "wait: pid abc is not a child of this shell" with 127).
#
# cases/156 covers a numeric pid that is not a child (127, silent in both).
wait abc
echo "wait st=$?"
kill %%
echo "kill st=$?"
