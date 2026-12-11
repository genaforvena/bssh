#!/bin/sh
# umask reports the mask the shell started with, and a mask set with
# `umask MASK` is inherited by the shell's own redirections and by the
# commands it starts: after `umask 000`, both `: > f` and `touch f` make
# 0666 files. bssh used to start at 022 and keep the new mask to itself.
umask
umask 000
: > redir
touch ext
ls -l redir ext | cut -c1-10
umask
