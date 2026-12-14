#!/bin/sh
# The /dev/full write error, and the redirect-open wording it once shared.
#   `echo hi > /dev/full`: dash prints `echo: I/O error` and the command
#   exits 1; bssh prints nothing and exits 0, so a lost write is invisible.
#   Other writes to a full disk are in write-errors-lost.sh.
#
#   The redirect-open wording used to differ too (dash `cannot create FILE:
#   Directory nonexistent`, bssh `open FILE: no such file or directory`);
#   bssh now words it as dash does, and TestRedirectOpenErrorWordsLikeDash
#   pins it.
#
#   sh redirect-open-write-errors.sh
#   bssh net redirect-open-write-errors.sh
echo x > /nonexistent/dir/f; echo "open rc=$?"
echo hi > /dev/full; echo "full rc=$?"
