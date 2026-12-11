#!/bin/sh
# The umask builtin only masks files the shell itself creates: the process
# mask external commands inherit is never changed, and the shell starts at
# 022 whatever mask it was started with. Found by breaker 2026-12-11 at
# 8858369: with an outer mask of 077, dash starts at 077 while bssh prints
# 022; after `umask 000`, dash's `touch` makes 0666 files, bssh's 0644.
umask
umask 000
: > shellredir
touch extcmd
ls -l shellredir extcmd | cut -c1-10
