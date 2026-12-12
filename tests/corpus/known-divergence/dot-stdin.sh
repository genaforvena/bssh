#!/bin/sh
# `. FILE` with FILE a here-document on stdin: bssh runs nothing, while
# dash, busybox ash and bash --posix run the text and keep its `return`.
#
#   sh dot-stdin.sh
#   bssh net dot-stdin.sh
#
# bssh: after=0 (nothing from the dotted text)
# sh:   sourced after=5
#
# With a pipe (`echo x | . /dev/stdin`) bssh reads nothing either, and the
# writer's SIGPIPE then kills the shell (141): see sigpipe-kills-shell.sh.
# Measured 2026-12-12 at HEAD 1b60596.
. /dev/stdin <<E
echo sourced
return 5
E
echo "after=$?"
