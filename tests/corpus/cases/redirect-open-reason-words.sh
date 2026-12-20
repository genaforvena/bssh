#!/bin/sh
# A redirect open that fails with ENOTDIR or ENAMETOOLONG: dash prints the C
# library's reason, capitalized ("Directory nonexistent", "No such file",
# "File name too long"); bssh printed Go's lower-case errno text. Both paths
# here are absolute and the same on both sides (/dev/null, and the long name
# as typed), so the comparison is deterministic.
#
#   sh redirect-open-reason-words.sh
#   bssh net redirect-open-reason-words.sh
# bash --posix exits 1 where dash exits 2, so the sanity run skips this case
# (see the .no-sanity); row 2.1 still runs it against bssh.
echo x > /dev/null/x; echo "out-enotdir rc=$?"
cat < /dev/null/x; echo "in-enotdir rc=$?"
long=/$(printf 'x%.0s' $(seq 5000))
echo x > "$long"; echo "out-nametoolong rc=$?"
cat < "$long"; echo "in-nametoolong rc=$?"
