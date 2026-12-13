#!/bin/sh
# `hash` statuses agree across sh implementations: `hash CMD` remembers a
# command (0), `hash nosuch` is not found (1), and `hash -r` then bare
# `hash` lists nothing. The listing format itself is dash-specific
# (`/usr/bin/ls` per line, `type` says tracked alias) versus bash's
# `hits command` table, so it is pinned in TestHash and
# TestHash Go tests, not here.
hash -r
hash ls; echo st=$?
hash -r
hash
echo ---
hash nosuch; echo st=$?
