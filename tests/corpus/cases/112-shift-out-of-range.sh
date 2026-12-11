#!/bin/sh
# shift past the last parameter is a fatal error with status 2 in dash, the
# reference sh, and leaves the parameters alone: it used to exit 1 silently.
# Case 2.1 compares only stdout and exit status, so this prints nothing after
# the failing shift; the message goes to stderr, which shells word differently.
set a b c
shift 5
echo "unreachable rc=$?"
