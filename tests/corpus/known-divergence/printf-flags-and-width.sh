#!/bin/sh
# printf conversions bssh does not implement yet, all portable between sh
# and bash:
#  - '%*d': the width comes from an argument (bssh: missing format char)
#  - the flags after % are ignored: %+d, % d, %#x, %#o
#  - %u and %i work as %d (bssh: invalid format char)
#  - a width or precision for %s and %c: %-5s, %.3s, %5c
#  - %b reads escapes: \0dd, \c (bssh: invalid format char)
printf '%*d\n' 5 3
printf '%+d % d %#x %#o\n' 3 3 255 8
printf '%u %i\n' -1 0x10
printf '%-5s|%.3s|%5c|\n' ab abcdef a
printf '%b\n' 'a\0b'
printf '%b\n' 'x\c y'
