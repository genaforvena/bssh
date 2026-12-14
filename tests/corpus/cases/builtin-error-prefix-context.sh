#!/bin/sh
# A builtin's error prefix and command -V's stream. dash:
#   FILE: LINE: shift: can't shift that many
# for every context (top level, function body, sourced file), where LINE is
# the line of the statement that failed; `command -V nosuch` prints
# "nosuch: not found" on stdout, rc 127.
# bssh now matches dash for all of these when the script is a file: the same
# prefix with the name as typed (relative or absolute), and command -V's
# not-found message on stdout with rc 127. It still differs for command
# text, where it says "bssh:" where dash says "sh:", and for [ errors,
# where it adds the statement position ("2:1:") after the line. Kept here
# because bash and the alpine ash differ too. TestBuiltinErrorPrefix and
# TestCommandV pin the same behavior from inside bssh.
( set a; shift 5 ); echo "rc=$?"
f() { set a; shift 5; }
( f ); echo "rc=$?"
printf 'echo in-inc\nshift 5\n' > inc.sh
( . ./inc.sh ); echo "rc=$?"
command -V nosuch_xyz >out.txt 2>err.txt
echo "rc=$? out=$(cat out.txt) err=$(cat err.txt)"
rm -f inc.sh out.txt err.txt
