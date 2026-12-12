#!/bin/sh
# `set -o` with no option name lists the shell's options; bssh also accepts
# two option names dash rejects.
#
# dash 0.5.12 prints its options padded in one fixed order on one screen
# ("errexit         off ..."), and `set +o` prints `set +o NAME` lines; bssh
# at HEAD 5756dbc prints "NAME<TAB>on|off" pairs in a different order and
# different set (it has pipefail, lacks ignoreeof/monitor/emacs/vi...).
# `set -o pipefail` is `set: Illegal option -o pipefail` (status 2) in dash
# and accepted by bssh, where it changes a pipeline's status:
# `false | true` is 1 with it. `shopt` is `not found` (127) in dash and a
# bash-style option list in bssh. The dash run stops at `set -o pipefail`
# (status 2, nothing after it runs), so the last lines are bssh only.
#
# Measured 2026-12-12 at HEAD 5756dbc with dash 0.5.12.
set -o | sort
set +o | sort
set -o pipefail; echo "pipefail rc=$?"
false | true; echo "pipe=$?"
shopt >/dev/null; echo "shopt rc=$?"
