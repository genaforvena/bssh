#!/bin/sh
# /dev/stdout and /dev/stderr resolve to the process's descriptors when they
# are opened, not to the shell's saved copies of them.
#
# With stdout redirected, a write to /dev/stdout goes where descriptor 1
# points now: into the file. dash, bash and bash --posix all put it there.
# bssh at HEAD 1aa3873 keeps the old copy: the write goes to the terminal
# (twice: the redirect's own output too), and the file gets the shell's
# echoes instead. Same for /dev/stderr under 2> FILE and `exec 2>&1`.
#
# bssh: out A C D F, err E, group A C, errfile empty
# sh:   out B C D F E, err empty, group B C, errfile E
{ echo A; echo B > /dev/stdout; echo C; } > group.txt
cat group.txt
{ echo D; echo E > /dev/stderr; echo F; } 2> errfile.txt
cat errfile.txt
