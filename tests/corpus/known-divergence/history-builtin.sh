#!/bin/sh
# `history` is bash's builtin: dash has no such command (`history: not found`,
# 127), while bssh keeps the shell's own history list and lists, edits and
# saves it. This records the family (like bash-only-builtins.sh's siblings),
# not a bug: the owner's `home history` is the real use.
#
#   sh history-builtin.sh
#   bssh net history-builtin.sh
#
# In bssh (measured 2026-12-22 at HEAD b9dc1e9, one-machine alpha.net):
# each block below prints the numbered entries, and the file options
# round-trip through a temp file.
history -s one
history -s 'two three'
history
history 1
history -d 1
history
# -p expands references to the list, so set it first: !1 is one, and a
# :s/two/.../ on !2 (whose line is "two three") is two three with two replaced.
history -c
history -s one
history -s 'two three'
history -p '!1' '!2:s/two/TWO/' plain
history -c
history
f=${TMPDIR:-/tmp}/history-builtin.$$
history -s a
history -s b
history -w "$f"
history -c
history -r "$f"
history
rm -f "$f"
# A bad option is 2 with bash's usage line; a bad position is 1.
history -bogus
echo "bad option=$?"
history -d 9
echo "bad position=$?"
