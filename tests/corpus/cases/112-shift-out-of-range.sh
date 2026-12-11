#!/bin/sh
# shift past the last parameter is a fatal error with status 2 in dash, the
# reference sh, and leaves the parameters alone: it used to exit 1 silently.
# A negative count is an illegal number, also status 2.
# Found by breaker 2026-12-11 at c3274f2.
shift 5
echo "after rc=$?"
set a b
shift -1
echo "after rc=$? n=$#"
