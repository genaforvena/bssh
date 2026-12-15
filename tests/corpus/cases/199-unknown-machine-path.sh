#!/bin/sh
# A path whose first component is not a machine of the network: the program
# that gets it must complain about the missing path with its own wording and
# status, not bssh with a message about the machine. `ls` is the case the
# owner's log has (usage classes a26ae158, 85cb91e6, f72ca535): the novice
# task list's "list a path that does not exist". `cat` is not here yet: bssh
# answers it itself (`nosuchmachine-xyz is not a machine of alpha`), which is
# a design question, not this case's.
#
# The case ends on the command's real status so the runner compares it.
ls /no-such-machine-xyz
echo status=$?
ls /nonexistent-file-xyz
echo status=$?
ls /nonexistent-file-xyz
