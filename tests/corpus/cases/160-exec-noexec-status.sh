#!/bin/sh
# `exec` of a file that exists but cannot be run: the shell exits 126
# ("found but not executable"), not 127 ("not found").
#
# dash and bash --posix both exit 126 with `exec: FILE: Permission denied`;
# bssh at HEAD 1a84dab does not exec at all in this case: it reports
# `bssh: "./noexecfile": no command` and exits 127. The distinction matters
# to scripts that check for 126 vs 127. A missing file is 127 in both.
#
# bssh: existing-noexec=127
# sh:   existing-noexec=126
printf '#!/bin/sh\necho ran\n' > noexec
chmod 644 noexec
exec ./noexec
echo "existing-noexec=$?"
