#!/bin/sh
# `command -p CMD`: run CMD with a default PATH. It is a POSIX option that
# dash supports; bssh at HEAD 6310d64 rejects it with
# `command: invalid option "-p"` and exits 2. `command -p nosuchcmd` is 127
# in dash (the command does not exist), 2 in bssh (the option is bad).
#
# bssh: (command: invalid option "-p", exit 2)
# sh:   path-command / cp=0
command -p echo path-command
echo "cp=$?"
