#!/bin/sh
# A bare `return` keeps the status of the last command; it used to return 0.
# Found by breaker 2026-12-11 at 3a5a81a.
f() { false; return; }
f
echo "rc=$?"
g() { true; return; }
g
echo "rc=$?"
# An explicit status still wins, and a failing last command is kept in a
# sourced file too.
h() { false; return 3; }
h
echo "rc=$?"
