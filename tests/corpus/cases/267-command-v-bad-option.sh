#!/bin/sh
# `command` with an option it does not have: dash reads one option group,
# so `-a` is "Illegal option -a" (exit 2) whichever other option shares the
# word, and the command after it never runs. bssh accepted -a (bash has it,
# for `command -v -a`: every match, not just the first), so `command -v -a`
# listed a command instead of failing. The owner's usage log hit it with
# `command -v nosuchprog git`, which is the plain form.
command -v -a
echo "rc=$?"
command -v -a echo
echo "rc=$?"
command -a -v echo
echo "rc=$?"
command -V -a
echo "rc=$?"
command -v -p echo
echo "rc=$?"
