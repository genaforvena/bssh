#!/bin/sh
# `command -p`: run the command as if PATH were the system's default path
# (getconf PATH). dash finds its own builtins there (echo, printf, true)
# but no function, and the program it starts still sees the shell's PATH.
# A name the default path does not hold is dash's "not found", 127.
# bssh used to reject -p as an illegal option (known-divergence/command-p.sh).
command -p echo path-command
echo "cp=$?"
f() { echo function-ran; }
# What the -p child sees depends on the system's default path: this host's
# dash execs through /usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin
# while getconf PATH says /bin:/usr/bin, and the child here keeps the
# shell's own PATH. So the child's PATH is not compared.
command -p f
echo "f=$?"
PATH=/nonexistent command -p printf '%s\n' printf-ran
echo "printf=$?"
# The default path finds sh even when PATH does not.
PATH=/nonexistent command -p sh -c 'exit 7'
echo "sh=$?"
# -v and -V describe what the default path finds, builtins included.
PATH=/nonexistent command -pv true
echo "pv=$?"
PATH=/nonexistent command -pV true
echo "pV=$?"
PATH=/nonexistent command -p nosuch_xyz
echo "missing=$?"
