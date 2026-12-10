#!/bin/sh
# printf format conversions bssh gets wrong: uppercase %X is rejected as an
# "invalid format char", and %d of a quoted character ('A) gives 0, not 65.
#
#   sh: FF 65 10    bssh: (error) 0 10
printf '%X\n' 255
printf '%d\n' "'A"
printf '%o\n' 8
