#!/bin/sh
# `time` is a keyword in bssh (its parser is bash's), so `command -V time`
# says "time is a shell keyword" and `type time` follows it. sh runs
# /usr/bin/time and describes that instead:
#   time is /usr/bin/time
# Both run `time echo hi` as a timed pipeline, so only the description
# differs. Found by builder 2026-12-11 at 8597273.
command -V time
command -v time
