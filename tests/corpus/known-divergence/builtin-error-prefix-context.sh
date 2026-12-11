#!/bin/sh
# A builtin's error prefix and command -V's stream. dash:
#   FILE: LINE: shift: can't shift that many
# for every context (top level, function body, sourced file), where LINE is
# the line of the statement that failed; `command -V nosuch` prints
# "nosuch: not found" on stdout, rc 127.
# bssh at HEAD d063f99 prefixes with $0 and the line and moves command -V's
# not-found message to stdout, but only when the script is a file: it prints
# the absolute path where dash prints the name as typed, and for -c text
# it says "bssh:" where dash says "sh:". TestBuiltinErrorPrefix and
# TestCommandV pin the same behavior from inside bssh.
( set a; shift 5 ); echo "rc=$?"
f() { set a; shift 5; }
( f ); echo "rc=$?"
printf 'echo in-inc\nshift 5\n' > inc.sh
( . ./inc.sh ); echo "rc=$?"
command -V nosuch_xyz >out.txt 2>err.txt
echo "rc=$? out=$(cat out.txt) err=$(cat err.txt)"
rm -f inc.sh out.txt err.txt
