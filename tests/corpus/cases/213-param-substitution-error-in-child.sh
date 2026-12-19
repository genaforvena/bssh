#!/bin/sh
# A `Bad substitution` inside a CHILD of the line -- a ( ) group, a pipeline
# element, a command substitution -- ends only that child in dash, and the
# script carries on; at top level the shell itself ends, with status 2.
# Found by breaker 2026-12-18 at HEAD 520d39b (dash 0.5.12, one-machine
# network); bssh then ended the whole script in every form, because its
# parser rejected `${a b}` while reading the line. Fixed 2026-12-18: dash's
# parser accepts it (`dash -n` exits 0) and rejects the expansion when it
# runs, so bssh's parser now keeps the text up to the closing `}` and marks it
# (ParamExp.BadName), and the expander reports `Bad substitution` at run
# time. TestBadSubstitutionEndsTheChild (internal/session/fatal_test.go)
# pins the wording, status and stdout of each form.
#
# The `$?` values are dash's (0.5.12 and alpine's 0.5.13.5 agree): a
# subshell's or a command substitution's failure leaves its status, and a
# pipeline element's does not (the pipeline's status is `cat`'s).
( echo ${a b} ); echo after $?
echo ${a b} | cat; echo after-pipe $?
x=$(echo ${a b}); echo after-assign $?
