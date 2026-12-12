#!/bin/sh
# getopts with an unknown option: dash prints `Illegal option -x` (on stdout
# when stderr is redirected, as here), bssh prints the bash wording
# `getopts: illegal option -- "x"` to stderr. The status and OPTIND agree.
# getopts-status.sh records the empty-opts-string variant.
#
#   sh getopts-illegal-wording.sh
#   bssh net getopts-illegal-wording.sh
#
# dash: Illegal option -x / 0 2
# bssh: getopts: illegal option -- "x" / 0 2
getopts ab o -x 2>&1
echo "$? $OPTIND"
