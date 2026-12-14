#!/bin/sh
# `! ! cmd`: dash rejects a doubled `!` at parse time with status 2, and
# bssh does too now (`Syntax error: "!" unexpected`, after 70d9fc8).
# bash --posix accepts it (status 0), so the sanity run skips this case,
# see the .no-sanity marker beside it; against bssh it must pass.
#
#   dash: FILE: 15: Syntax error: "!" unexpected    exit 2
#   bssh: FILE:15:3: Syntax error: "!" unexpected   exit 2
#   bash --posix: runs `after`                      exit 0
#
# A single `! true` is 1 and `! false` is 0 in every shell.
#
# Measured 2026-12-14 at HEAD 1eac5c1 with dash 0.5.12 and bash 5.2.
! true; echo "not=$?"
! false; echo "not2=$?"
! ! false
echo after
