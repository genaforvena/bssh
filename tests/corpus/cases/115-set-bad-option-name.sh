#!/bin/sh
# `set -o badname` inside a subshell: the error is fatal there (a special
# builtin's error ends a non-interactive shell), but only the subshell dies,
# so `echo after` is skipped and the parent still prints `done`.
( set -o badname; echo after ) 2>/dev/null
echo done
