#!/bin/sh
# A trapped signal while the shell waits inside a builtin: dash interrupts
# the `read` (open of the fifo) with EINTR, runs the trap with $? = 2 (the
# interrupted open's status), and `read` itself fails with status 2 and an
# empty value. bssh lets the read finish normally: the trap runs later with
# $? = 0, `read` returns 0 and keeps the line the writer sent.
#
# bssh: trapped st=0 / read=0 x=hi
# sh:   trapped st=2 / read=2 x= (plus "cannot open fifo3: Interrupted
#       system call" on stderr)
trap 'echo trapped st=$?' USR1
fifo=/tmp/bssh-probe-fifo-$$
rm -f "$fifo"; mkfifo "$fifo"
(sleep 0.5; echo hi > "$fifo") &
(sleep 0.1; kill -USR1 $$) &
read x < "$fifo"; echo "read=$? x=$x"
rm -f "$fifo"
