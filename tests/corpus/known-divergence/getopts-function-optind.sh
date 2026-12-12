#!/bin/sh
# getopts inside a function: POSIX makes OPTIND local to a function call, so
# dash starts the call's getopts at OPTIND=1 (finds nothing, opt=?) and the
# caller's OPTIND stays 2 afterwards. bssh shares one OPTIND: the function
# continues at 2 (no option left, opt=?) and resets the caller's to 2.
#
# bssh: top=a:2 in-f=?:2 after=?:2
# sh:   top=a:2 in-f=?:1 after=?:2
f() { getopts a opt; echo "in-f=$opt:$OPTIND"; }
set -- -a x
getopts a o; echo "top=$o:$OPTIND"
f
getopts a o; echo "after=$o:$OPTIND"
