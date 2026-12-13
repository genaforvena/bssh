#!/bin/sh
# A command word that exists but cannot be run: the shell says
# `Permission denied` and continues with status 126, for a directory and for a
# file without the execute bit alike; a missing name is 127 `not found`.
# dash 0.5.12 and bash --posix both exit 126 (bash says `Is a directory` for
# the directory); bssh at HEAD 5ee5428 said `no command` and exited 127.
# The message differs per shell; only stdout and the status are compared here.
mkdir d
printf '#!/bin/sh\necho ran\n' > noexec
chmod 644 noexec
./d 2>/dev/null
echo "dir=$?"
./noexec 2>/dev/null
echo "noexec=$?"
./missing 2>/dev/null
echo "missing=$?"
