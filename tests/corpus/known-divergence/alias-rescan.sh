#!/bin/sh
# `alias` rescans the replacement's first word: dash expands an alias chain
# (`alias a='echo A'; alias b='a'; b` runs `echo A`), and stops on a loop
# (`alias a=b b=a; a` is `a: not found`). bssh expands one level only, so the
# same scripts say `bssh: "a": no command` (127). Same for a chain of any
# length and for an alias whose value starts with another alias plus words
# (`alias a='b x'`).
#
#   sh alias-rescan.sh
#   bssh net alias-rescan.sh
alias a='echo A'
alias b='a'
b
alias c=b
alias b=c
c
alias x=y
alias y='echo Y'
x
echo done
