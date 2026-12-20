#!/bin/sh
# A redirect open that fails with ENOTDIR or ELOOP, or that names a relative
# path: dash words it with its own text and the path as typed, bssh with Go's
# errno text and the path made absolute.
#
# sh:   cannot create FILE: Directory nonexistent   (output)
#       cannot open FILE: No such file             (input)
#       cannot create FILE: Too many levels of symbolic links
# bssh: cannot create /ABS/FILE: not a directory
#       cannot open /ABS/FILE: not a directory
#       cannot create /ABS/loop: too many levels of symbolic links
# Status 2 in both. `dashOpenError` (shellquirk/mvdan/interp/runner.go)
# maps ErrNotExist/ErrExist/ErrPermission/EISDIR only; the path is made
# absolute by DefaultOpenHandler (handler.go) before the open.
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
