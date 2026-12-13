#!/bin/sh
# `set -o` and `set +o` with no option name: bssh prints dash's shape
# ("Current option settings" header, NAME padded to 16 columns, on|off, in
# dash's order), and that is the whole difference from dash 0.5.12 -- the
# two listings match there (case 151 did, against bssh). It stays out of
# cases/ because the references disagree on the listing itself: bash --posix
# prints NAME<TAB>state with its own set (braceexpand, hashall, posix...),
# and alpine's dash 0.5.13 has pipefail where 0.5.12 has privileged, so
# even two dashes differ. The portable part (reading an option's state and
# the `set -o NAME` line back) is cases/152-set-o-state.sh.
#
#   sh set-o-listing.sh
#   bssh net set-o-listing.sh
#
# Measured 2026-12-13 at HEAD cba2a99 with dash 0.5.12: identical output.
set -o
set +o
