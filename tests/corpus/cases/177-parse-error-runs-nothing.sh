#!/bin/sh
# A parse error on a line that also holds complete statements: sh parses the
# whole line before it runs any of it, so nothing on it runs, and a line that
# ended incomplete (waiting for its `|`'s command) runs nothing either.
#
#   sh 177-parse-error-runs-nothing.sh
#   bssh net 177-parse-error-runs-nothing.sh
#
# dash 0.5.12: `Syntax error: end of file unexpected`, status 2, no stdout.
# bssh at fed6f1a ran `one` once when the line looked incomplete and again
# when the error arrived; `printf run >> f; b |` wrote f twice.
echo one; b |
