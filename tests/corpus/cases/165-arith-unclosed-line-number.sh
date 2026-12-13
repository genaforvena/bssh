#!/bin/sh
# The line number of "Syntax error: Missing '))'": dash reads to the end of
# the input before it reports, so it names the line one past the last input
# line (a trailing blank or comment line counts; a final line without a
# newline counts as a line). bssh's parser reports the line the expansion is
# on. Fixed at HEAD after b7aa8be: bssh now agrees with dash.
#
#   dash: 2: Syntax error: Missing '))'     (file is one line + newline)
#
# Measured 2026-12-13 with dash 0.5.12.
echo $(( (1))
