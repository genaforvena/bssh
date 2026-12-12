#!/bin/sh
# Bash's special variables LINENO and RANDOM: dash has neither (empty
# expansion), bssh at HEAD 6310d64 has both (LINENO is the line number,
# RANDOM a random number). Under design rule 5 (bssh follows sh) this is a
# divergence until bssh drops them or the reference is chosen.
#
# bssh: lineno=2 random=set
# sh:   lineno=none random=
echo "lineno=${LINENO:-none}"
echo "random=${RANDOM:+set}"
