#!/bin/sh
# A "(" where a word could start, right after a command name, is a parse error
# in both shells, with the same wording since 2026-12-13: bssh says
# `Syntax error: word unexpected (expecting ")")`, as dash does, at the
# column of the word.
#
#   dash: FILE: 1: Syntax error: word unexpected (expecting ")")
#   bssh: bssh: FILE:1:8: Syntax error: word unexpected (expecting ")")
#
# dash reads "(" as the start of a subshell only where a command may start;
# after "echo" it takes the word "(" and wants it closed.
#
#   sh subshell-paren-syntax.sh
#   bssh net subshell-paren-syntax.sh
echo ( a )
echo after
