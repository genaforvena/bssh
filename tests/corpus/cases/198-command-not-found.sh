#!/bin/sh
# A program that is not on PATH: status 127. bssh prints its own line,
# `bssh: "NAME": no command` (design, "what the machine does not have"), and
# the owner's log carries it (usage classes 96f725ab, 92597ff8, c7969aa6):
# the novice task list's "run a program that does not exist". This pins the
# status; the wording is design, not dash's.
#
# The case ends on the command's real status so the runner compares it.
nosuchprog-from-the-case
echo status=$?
nosuchprog-from-the-case
