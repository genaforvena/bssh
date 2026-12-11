#!/bin/sh
# `command -V` describes a command like `type`, and `command -v` prints
# where it is: bssh used to reject -V as an invalid option.
command -V echo
echo "rc=$?"
command -v echo
echo "rc=$?"
