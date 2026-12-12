#!/bin/sh
# `wait` with a word that is not a number, and `kill %%` with no job.
#
# dash:
#   FILE: 1: wait: Illegal number: abc          status 2
#   FILE: 1: kill: No current job                status 2
# bssh at HEAD 585ca9c:
#   FILE: 1: wait: pid abc is not a child of this shell   127
#   FILE: 1: kill: No such job: %%                         2
#
# wait-nonchild-message.sh covers a numeric pid that is not a child (both
# 127, message differs). Measured 2026-12-12 with dash 0.5.12.
wait abc
echo "wait st=$?"
kill %%
echo "kill st=$?"
