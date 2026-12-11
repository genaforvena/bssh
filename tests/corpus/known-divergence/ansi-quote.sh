#!/bin/sh
# `$'...'` ANSI-C quoting is a bash extension: dash keeps the `$` and the
# raw text, so `echo $'\t|'` prints `$\t|` and dash's echo turns the
# backslash-t into a tab. bssh expands the escape itself and prints a tab.
# Same visible bytes here by accident of echo, so compare with printf.
printf '%s\n' $'\t|'
