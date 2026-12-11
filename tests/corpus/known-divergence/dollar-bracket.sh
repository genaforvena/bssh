#!/bin/sh
# `$[expr]` is the old bash form of `$((expr))`. dash and busybox ash keep it
# literal (`$[1+2]`); bash and bssh expand it (`3`).
#
#   sh dollar-bracket.sh
#   bssh net dollar-bracket.sh
#
# Found by breaker 2026-12-11 on ad1be79.
echo $[1+2]
