#!/bin/sh
# `command -p` and `fg` with no job.
#
# dash runs `command -p CMD` with a default PATH; bssh at HEAD 5756dbc says
# `command: Illegal option -p` (status 2). With no terminal and no job,
# dash says `fg: No current job` (status 2); bssh says `fg: no job control`
# (status 1). `jobs`, `wait` with nothing to wait for and `times` are 0 in
# both.
#
# Measured 2026-12-12 at HEAD 5756dbc with dash 0.5.12.
command -p ls / >/dev/null; echo "command-p=$?"
fg 2>&1; echo "fg=$?"
jobs; echo "jobs=$?"
