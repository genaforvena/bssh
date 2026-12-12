#!/bin/sh
# `set -o vi|emacs|nolog`: dash 0.5.12 accepts all three (0); bssh rejects
# each with `set: Illegal option -o NAME` and status 2. busybox ash accepts
# vi, rejects emacs and nolog (1). Same class as set-v-verbose.sh and
# set-bad-option-name.sh: an option name bssh does not know.
#
#   sh set-edit-options.sh
#   bssh net set-edit-options.sh
#
# Measured 2026-12-12 on bf0948d. Found by breaker.
set -o vi; echo "vi=$?"
set -o emacs; echo "emacs=$?"
set -o nolog; echo "nolog=$?"
