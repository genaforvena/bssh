#!/bin/sh
# A bad arithmetic literal is worded differently: `$((08))` and `$((0x))`
# are `arithmetic expression: expecting EOF: " 08 "` in dash and
# `arithmetic syntax error` in ash; bssh uses bash's wording,
# `arithmetic expression: 08: value too great for base: " 08 "`. bash
# --posix itself accepts `0x` as 0 and rejects `08`. bssh's own prefix
# (script: line) matches dash.
#
#   sh arith-literal-wording.sh
#   bssh net arith-literal-wording.sh
#
# Measured 2026-12-12 on 8837302.
echo $(( 08 )); echo after
