#!/bin/sh
# printf format conversions bssh gets wrong: a precision (%.2s, %5.2f, %.3d)
# and the floating conversions %f and %e are rejected as "invalid format
# char". Uppercase %X, %d of a quoted character ('A) and plain %o are fixed.
#
#   sh: ab 3.14 2.500000 007 1.234500e+03    bssh: (error) for the first five
printf '%.2s\n' abcdef
printf '%5.2f\n' 3.14159
printf '%f\n' 2.5
printf '%.3d\n' 7
printf '%e\n' 1234.5
