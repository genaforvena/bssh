#!/bin/sh
# dash, the reference sh, exits 2 on a shift past the last parameter; bash
# --posix prints the error but carries on with status 0, so the portability
# check (sh vs bash --posix) cannot hold this case. bssh matches dash.
# Covered by TestShiftOutOfRange in internal/session/exec_test.go.
set a b c
shift 5
echo "rc=$?"
