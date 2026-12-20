#!/bin/sh
# A redirect open that names a relative path: dash prints the path as typed,
# bssh prints it made absolute (the open handler joins the shell's directory
# before opening). The reason texts agree now, including ENOTDIR, ELOOP and
# ENAMETOOLONG (fixed 2026-12-20 in `dashOpenError`,
# shellquirk/mvdan/interp/runner.go).
#
# sh:   cannot create FILE: Directory nonexistent   (output)
#       cannot open FILE: No such file             (input)
# bssh: cannot create /ABS/FILE: Directory nonexistent
#       cannot open /ABS/FILE: No such file
# Status 2 in both.
#
#   sh redirect-open-enotdir-eloop.sh
#   bssh net redirect-open-enotdir-eloop.sh
mkdir d
: > d/file
echo x > d/file/x; echo "out-enotdir rc=$?"
cat < d/file/x; echo "in-enotdir rc=$?"
ln -s loop loop
echo x > loop; echo "out-eloop rc=$?"
cat < loop; echo "in-eloop rc=$?"
echo x > nodir/f; echo "out-relative rc=$?"
cat < nodir/f; echo "in-relative rc=$?"
long=$(printf 'x%.0s' $(seq 5000))
echo x > "$long"; echo "out-nametoolong rc=$?"
