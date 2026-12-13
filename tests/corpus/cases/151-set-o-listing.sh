#!/bin/sh
# `set -o` and `set +o` with no option name: dash's "Current option
# settings" header, NAME padded to 16 columns and on|off in dash's order,
# then `set -o NAME`/`set +o NAME` lines. bssh listed NAME<TAB>state in its
# own order, without the header, and included pipefail.
set -o
set +o
