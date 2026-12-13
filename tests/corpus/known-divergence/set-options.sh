#!/bin/sh
# `shopt` is a bash builtin bssh keeps: dash has no such command ("not
# found", status 127) and bssh prints a bash-style option list. The `set -o`
# and `set +o` listings and `set -o pipefail` (dash: "Illegal option -o
# pipefail", status 2) now match dash 0.5.12 and are covered by
# cases/152-set-o-state.sh and internal/session/fatal_test.go.
#
# Measured 2026-12-13 with dash 0.5.12.
shopt >/dev/null; echo "shopt rc=$?"
