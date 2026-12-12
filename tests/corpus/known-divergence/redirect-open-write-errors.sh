#!/bin/sh
# Redirect-open error wording and the /dev/full write error.
#
#   1. `> /nonexistent/dir/f`: both shells exit the command with 2, but the
#      message differs:
#        dash: cannot create /nonexistent/dir/f: Directory nonexistent
#        bssh: open /nonexistent/dir/f: no such file or directory
#      (noclobber-status.sh records the same shape for an existing file:
#      dash `cannot create FILE: File exists`, bssh `open FILE: file already
#      exists`.)
#
#   2. `echo hi > /dev/full`: dash prints `echo: I/O error` and the command
#      exits 1; bssh at HEAD 52ed175 prints nothing and exits 0, so a lost
#      write is invisible. Other writes to a full disk are in
#      write-errors-lost.sh.
#
#   sh redirect-open-write-errors.sh
#   bssh net redirect-open-write-errors.sh
echo x > /nonexistent/dir/f; echo "open rc=$?"
echo hi > /dev/full; echo "full rc=$?"
