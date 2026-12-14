#!/bin/sh
# `wait` on a job it already collected: dash forgets the job, bssh keeps it.
#
# Measured 2026-12-14 at HEAD 97887b1 (dash 0.5.12), bssh built from that
# commit on the one-machine alpha.net network:
#
#   (exit 3) & p=$!; wait $p; wait $p; echo st=$?
#     dash: st=3     bssh: st=3      (the job is still in the table in both)
#   (exit 3) & p=$!; wait $p; sleep 0.1; wait $p; echo st=$?
#     dash: st=127   bssh: st=3
#   (exit 3) & p=$!; wait $p; jobs >/dev/null; wait $p; echo st=$?
#     dash: st=127   bssh: st=3
#   (exit 3) & p=$!; wait $p; (exit 4) & wait $p; echo st=$?
#     dash: st=127   bssh: st=3
#   sleep 0.1 & p=$!; wait $p; sleep 0.1; wait $p; echo st=$?
#     dash: st=127   bssh: st=0
#
# In dash a waited job is dropped from the job table, so a later `wait` on
# its pid finds no child and returns 127 (silently). In bssh the bgProc
# stays in r.bgProcs with its exit status, and lookupBgProc matches it by id
# again, so `wait $p` returns the old status (and `sleep 0.1 & wait $p` after
# a wait returns 0). Deterministic: 20 of 20 runs for the kill -9 form
#   sleep 0.1 & p=$!; kill -9 $p; wait $p; sleep 0.1; wait $p
# print st=137 in bssh (dash: Killed, then st=127).
#
# bash --posix says `wait: pid N is not a child of this shell` (127) for the
# second wait, so dash and bash agree on the status here and bssh is alone.
(exit 3) & p=$!
wait $p
sleep 0.1
wait $p
echo "subshell=$?"
sleep 0.1 & p=$!
wait $p
sleep 0.1
wait $p
echo "sleep=$?"
