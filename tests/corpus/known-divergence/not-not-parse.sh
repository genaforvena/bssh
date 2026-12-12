#!/bin/sh
# `! ! cmd`: dash rejects it at parse time; bssh accepts the first `!` and
# then reports its own message.
#
#   ! ! false
#   dash: FILE: 3: Syntax error: "!" unexpected
#   bssh at HEAD 76fb735: bssh: FILE:14:1: cannot negate a command multiple times
#
# dash exits 2 and `after` never runs; bssh prints the error and exits 0.
# A single `! true` is 1 and `! false` is 0 in both.
#
# Measured 2026-12-12 at HEAD 76fb735 with dash 0.5.12.
! true; echo "not=$?"
! false; echo "not2=$?"
! ! false
echo after
