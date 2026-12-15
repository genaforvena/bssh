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
#   sh 190-getopts-diagnostics.sh
#   bssh net 190-getopts-diagnostics.sh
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
