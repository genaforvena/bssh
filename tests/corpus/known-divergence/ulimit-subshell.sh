#!/bin/sh
# A subshell must not leak a resource-limit change to its parent: in dash
# `(ulimit -S -n 100)` lowers the soft limit only inside the subshell, so the
# parent still reports its old value. In bssh the change persists after the
# subshell exits. A bare `ulimit -n N` that the kernel refuses also differs in
# wording: dash "error setting limit (Operation not permitted)", bssh
# "error setting limit (operation not permitted)".
#
# bssh: changed
# sh:   same
before=$(ulimit -S -n)
(ulimit -S -n 100 2>/dev/null)
after=$(ulimit -S -n)
if [ "$before" = "$after" ]; then echo same; else echo changed; fi
