#!/bin/sh
# A fatal expansion error in a declaration with no assignment still lists
# the variables in bssh, and not in dash. Found by breaker 2026-12-18 at HEAD
# f7681d5 (dash 0.5.12, one-machine network).
#
#   export ${x?}
#     dash: x: parameter not set, exit 2, nothing on stdout
#     bssh: x: parameter not set, then the whole `export -p` listing on
#           stdout (declare -x ...), exit 2
#
# Same for `export $x` with set -u. The exit status agrees; the listing is
# the divergence. Cause: after the expansion error the declaration loop
# continues to the `if !named { listDecls }` branch (runner.go), which
# prints the listing. The listing's format itself is already
# export-p-format.sh's divergence. The pre-f7681d5 binary did the same.
#
#   dash export-error-still-lists.sh
#   bssh net export-error-still-lists.sh
export ${x?}
