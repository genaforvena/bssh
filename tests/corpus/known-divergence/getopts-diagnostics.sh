#!/bin/sh
# getopts diagnostics are dash's, measured with dash 0.5.12:
#   illegal option: `Illegal option -x` on stderr, no `getopts:` word and no
#     `FILE: LINE: ` prefix, o=?, OPTARG unset, status 0;
#   missing argument: `No arg for -b option`, o=?, OPTARG unset, status 0,
#     and the next call returns 1 with OPTIND already past the option.
# bssh printed bash's `getopts: illegal option -- "x"` and `getopts: option
# requires an argument -- "b"` with the prefix, kept the bad option in OPTARG,
# gave o=: for a missing argument, and returned 1 for the missing-argument
# call. The messages go to stderr, so each is merged with 2>&1.
#
# Kept here, not in cases/: the two dashes disagree on the last line.
# `getopts :ab: o -b` (the name is followed by operands, so they are used
# instead of "$@") is `silent o=[?] st=1 arg=[]` in dash 0.5.12, but alpine's
# dash 0.5.13.5 gives `silent o=[:] st=0 arg=[b]`: it reads the operand as an
# option letter of the silent-mode string. bssh gives 0.5.13.5's answer (the
# operand is read as an option). The lines before it match both dashes.
#
#   sh getopts-diagnostics.sh
#   bssh net getopts-diagnostics.sh
set -- -x
getopts ab o 2>&1; echo "illegal o=[$o] st=$? arg=[${OPTARG-unset}]"
OPTARG=keep
set -- -x
OPTIND=1
getopts ab o 2>&1; echo "illegal o=[$o] st=$? arg=[${OPTARG-unset}]"
set -- -b
OPTIND=1
getopts ab: o 2>&1; echo "missing o=[$o] st=$? arg=[${OPTARG-unset}] optind=$OPTIND"
getopts ab: o; echo "next o=[$o] st=$? optind=$OPTIND"
OPTIND=1
getopts :ab: o -b 2>&1; echo "silent o=[$o] st=$? arg=[$OPTARG]"
echo done
