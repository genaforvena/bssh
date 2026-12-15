#!/bin/sh
# `exit` with more than one argument. sh (dash) and ash read only the first,
# silently; bssh does too. bash --posix refuses with `exit: too many
# arguments`, and its status after that differs by version (1 in bash 5.2,
# 2 in bash 5.3), hence .no-sanity. `exit abc 2` is `Illegal number` (2)
# everywhere.
#
# Moved from known-divergence on 2026-12-15: dash 0.5.12 and 0.5.13.5
# both print a and exit 1, and so does bssh.
echo a; exit 1 2; echo b
