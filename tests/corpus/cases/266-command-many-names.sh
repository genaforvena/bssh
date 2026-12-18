#!/bin/sh
# `command -v` and `command -V` with several names: dash 0.5.12 describes
# only the first and ignores the rest, so this pins that. The owner's report
# (#994) expected one line per name "like sh", but that is bash's behavior:
# bash --posix prints every name and keeps going past a miss. Measured
# 2026-12-18 on the driver with dash 0.5.12 and bash 5:
#
#   command -v git tmux python3
#     dash:        /usr/bin/git
#     bash --posix: /usr/bin/git, /usr/bin/tmux, /usr/bin/python3
#
# The sanity run skips this case (see the .no-sanity marker) because the
# reference there is bash --posix, which disagrees with dash on purpose.
# Names are builtins so the output does not depend on what is installed.
command -v echo cd test
echo "rc=$?"
command -V echo cd test
echo "rc=$?"
command -v echo nosuch
echo "rc=$?"
command -v nosuch echo
echo "rc=$?"
