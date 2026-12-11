#!/bin/sh
# Only a pattern that starts with a literal dot matches a hidden name:
# `.h*` and `.?idden` list `.hidden`, while `*`, `[.]*` and `?hidden` do
# not. bssh used to let `[.]*` and `?hidden` match it.
mkdir d
cd d || exit 1
touch .hidden visible
printf '%s\n' .h*
printf '%s\n' .?idden
printf '%s\n' *
printf '%s\n' [.]*
printf '%s\n' ?hidden
printf '%s\n' .[x]*
