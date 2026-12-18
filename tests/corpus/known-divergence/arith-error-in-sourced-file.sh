#!/bin/sh
# An arithmetic error inside a sourced file: bssh names the outer script and
# quotes text sliced from the wrong source, dash names the sourced file and
# quotes the expression. Found by breaker 2026-12-18 at HEAD f7681d5
# (dash 0.5.12, one-machine network). Both exit 2 and stop the script.
#
#   arith-error-in-sourced-file.src:  y=$(( 1/0 ))
#   arith-error-in-sourced-file.sh:   . ./arith-error-in-sourced-file.src
#
#   dash: arith-error-in-sourced-file.sh: 1: ./arith-error-in-sourced-file.src:
#           arithmetic expression: division by zero: " 1/0 "
#   bssh: arith-error-in-sourced-file.sh: 1:
#           arithmetic expression: division by zero: "<garbage>"
#
# The garbage is the outer script's text at the offsets of the sourced
# file's expression: it depends on both files' lengths and names, so it is
# no useful message at all. The same happens for a plain assignment
# (`y=$(( 1/0 ))`) and for `. aa/s.sh`, `./aa/s.sh` and an absolute path, and
# with a correct expression the source is executed fine (only the error
# text is wrong). Cause: the expander's Source is the outer script's text
# (runner.go sets Source: r.source), while the expression's offsets belong
# to the sourced file. The pre-f7681d5 binary did the same, so it is not
# that commit's regression.
#
#   dash arith-error-in-sourced-file.sh
#   bssh net arith-error-in-sourced-file.sh
. ./arith-error-in-sourced-file.src
