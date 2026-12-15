#!/bin/sh
# getopts with an unknown option: the wording is dash's (`Illegal option
# -x`, no `getopts:` word, no `FILE: LINE: ` prefix), the status is 0 and
# OPTIND is 2. The message goes to stderr, merged here. bssh used to print
# bash's `getopts: illegal option -- "x"`.
#
# Moved from known-divergence on 2026-12-15: dash 0.5.12 and 0.5.13.5
# both print `Illegal option -x` and `0 2`, and so does bssh. bash --posix
# words it `illegal option -- x` with a prefix, hence .no-sanity.
getopts ab o -x 2>&1
echo "$? $OPTIND"
