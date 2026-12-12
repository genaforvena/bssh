#!/bin/sh
# A "(" where a word could start, right after a command name, is a parse error
# in both shells, but the wording differs and bssh names "foo(" whatever the
# command was.
#
#   dash: FILE: 1: Syntax error: word unexpected (expecting ")")
#   bssh: bssh: FILE:1:1: `foo(` must be followed by `)`
#
# dash reads "(" as the start of a subshell only where a command may start;
# after "echo" it takes the word "(" and wants it closed. bssh's message
# always says `foo(`, even for `echo (`, and points at column 1.
#
#   sh subshell-paren-syntax.sh
#   bssh net subshell-paren-syntax.sh
echo ( a )
echo after
