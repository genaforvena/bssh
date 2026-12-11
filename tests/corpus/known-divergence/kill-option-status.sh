#!/bin/sh
# kill option parsing: dash exits 2 ("Illegal option") for `-NOPE` and for
# `-n`, which it does not have; busybox ash, bash and bssh exit 1 for
# `-NOPE` and accept `-n 9`. bssh's message ("invalid signal specification")
# matches neither dash ("Illegal option -N") nor bash ("invalid signal spec").
#
#   sh kill-option-status.sh
#   bssh net kill-option-status.sh
#
# Found by breaker 2026-12-11 on 07bc3c5.
kill -NOPE 999999 2>/dev/null
echo "nope=$?"
kill -n 9 999999 2>/dev/null
echo "n9=$?"
