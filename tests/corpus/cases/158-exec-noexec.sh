#!/bin/sh
# `exec` of a file that exists but cannot be run: the shell exits 126
# ("found but not executable"), not 127 ("not found"). dash and bash --posix
# both exit 126; bssh at HEAD 1a84dab reported `no command` and exited 127.
# A missing file is 127 in both. The message differs (dash prefixes the
# line); only the status and stdout are compared here.
printf '#!/bin/sh\necho ran\n' > noexec
chmod 644 noexec
exec ./noexec
echo "existing-noexec=$?"
