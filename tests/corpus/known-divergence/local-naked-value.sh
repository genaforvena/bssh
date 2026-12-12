#!/bin/sh
# A naked `local x` in dash keeps the outer value; bssh starts it empty.
# Measured 2026-12-12 on 5d4f82d:
#   dash 0.5.12:   naked [keep] / global [keep] / assigned-then-local [changed] / exported [exp]
#   bash --posix:  naked []     / global [keep] / assigned-then-local []        / exported []
#   bssh:          naked []     / global [keep] / assigned-then-local []        / exported []
# bssh follows bash here. dash assigns the outer value into the new local
# (even one set earlier in the same function) and keeps export.
x=keep
f() { local x; echo "naked [$x]"; }
f
echo "global [$x]"
m() { x=changed; local x; echo "assigned-then-local [$x]"; }
x=before; m; echo "after [$x]"
e() { local x; echo "exported [$x]"; }
export x=exp; e
