#!/bin/sh
# A redirect open that fails with ENOTDIR or ELOOP: dash words it with its
# own text, bssh with Go's errno text.
#
# sh:   cannot create FILE: Directory nonexistent   (output)
#       cannot open FILE: No such file             (input)
#       cannot create FILE: Too many levels of symbolic links
# bssh: cannot create FILE: not a directory
#       cannot open FILE: not a directory
#       cannot create FILE: too many levels of symbolic links
# Status 2 in both. `dashOpenError` (shellquirk/mvdan/interp/runner.go)
# maps ErrNotExist/ErrExist/ErrPermission/EISDIR only.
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
