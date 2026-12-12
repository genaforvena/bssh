#!/bin/sh
# -p on builtins dash does not take it for: bssh accepts `umask -p`
# (prints `umask 0077`) and `pwd -p` wrongly says `invalid option: "-p"`;
# dash rejects both with `Illegal option -p`, status 2 each.
# Same wording class as builtin-option-wording.sh.
#
#   sh builtin-p-options.sh
#   bssh net builtin-p-options.sh
#
# Measured 2026-12-12 on 1285eee with dash 0.5.12. Found by breaker.
umask -p; echo st=$?
pwd -p; echo st=$?
