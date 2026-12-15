#!/bin/sh
# An alias is rescanned while the command is read: the first word it
# contributes is checked again, so a chain of any length ends at its last
# alias (b -> a -> echo A), and a loop (l1 -> l2 -> l1) stops at the alias
# already being read and runs it as a command, not found. A value ending in a
# blank makes the next word checked too (f='echo F ' expands g), and an empty
# value leaves nothing (e='' is as if e were not typed).
# bssh used to expand one level only ("a": no command).
#
#   sh 191-alias-rescan.sh
#   bssh net 191-alias-rescan.sh
alias a='echo A'
alias b=a
b
alias c=b
c
alias x=y
alias y='echo Y'
x
alias e=''
e echo hi
alias f='echo F '
alias g=echo
f g hi
alias p='q r'
alias q='echo Q'
p
alias l1=l2
alias l2=l1
l1 2>/dev/null
echo st=$?
echo done
