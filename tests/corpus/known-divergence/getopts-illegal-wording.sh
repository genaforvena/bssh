#!/bin/sh
# getopts with an unknown option: the wording is dash's now (`Illegal option
# -x`, no `getopts:` word, no `FILE: LINE: ` prefix; fixed 2026-12-15,
# cases/190-getopts-diagnostics.sh). This script stays as the measured record:
# the status and OPTIND agree; the message goes to stderr (merged here).
# getopts-status.sh records the joined-group OPTIND and the unknown-option
# status, still different.
#
#   sh getopts-illegal-wording.sh
#   bssh net getopts-illegal-wording.sh
#
# dash: Illegal option -x / 0 2
# bssh: Illegal option -x / 0 2 (was `getopts: illegal option -- "x"`)
getopts ab o -x 2>&1
echo "$? $OPTIND"
