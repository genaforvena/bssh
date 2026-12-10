# printf: the '0' flag pads with spaces for %s and %c (it only means zeros for
# numeric conversions), and a numeric conversion skips leading blanks in its
# argument: ' 12' is 12 with status 0, not a bad number.
# Busybox ash diverges on a partially-numeric argument ('  -3x' prints 0 and
# status 1; dash/bash print -3 and status 1), so that line is omitted here
# and noted only.
printf '[%05s]|\n' hi
printf '[%05c]|\n' x
printf '[%-05s]|\n' hi
printf '%d\n' ' 12'; echo "status=$?"
printf '%f\n' ' 1.5'; echo "status=$?"
