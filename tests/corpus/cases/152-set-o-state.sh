#!/bin/sh
# `set -o` and `set +o` with no option name, read the way every sh agrees:
# `set -o` lists NAME and on|off (dash pads NAME to a column and puts a
# header above it, bash prints NAME<TAB>state, bssh dash's shape), and
# `set +o` prints a `set -o NAME`/`set +o NAME` line that re-applies the
# state. The whole listing differs between references -- dash has its own
# option set and order, bash --posix has pipefail/posix/braceexpand,
# dash 0.5.12 has privileged and this one pipefail -- so case
# 151-set-o-listing is a one-machine case against dash 0.5.12 only, and
# this one compares the common subset (errexit, noglob) field by field.
optline() { set +o | grep " $1\$"; }
state() { set -o | grep "^$1 " | awk '{print $2}'; }
set -e
echo "errexit=$(state errexit) [$(optline errexit)]"
set +e
echo "errexit=$(state errexit) [$(optline errexit)]"
set -f
echo "noglob=$(state noglob) [$(optline noglob)]"
set +f
echo "noglob=$(state noglob) [$(optline noglob)]"
