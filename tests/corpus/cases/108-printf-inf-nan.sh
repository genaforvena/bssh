#!/bin/sh
# printf %f/%e/%g of inf or nan: C spelling (inf/-inf/nan/-nan, uppercase
# for %F/%E/%G), space padding to the width even with the 0 flag, and the
# +/space flags supply the sign. 1e999 overflows to inf and warns on
# stderr, but the script's status is the last echo.
printf '%f|' inf
printf '%e|' inf
printf '%g|' inf
printf '%G|' -inf
printf '%F|' nan
printf '%E|' nan
printf '%10f|' inf
printf '%-10f|' nan
printf '%.2f|' inf
printf '%f|' -nan
printf '%f|' Infinity
printf '%f|' 1e999
printf '%+f|' inf
printf '% f|' -nan
printf '%010f|' inf
printf '%#f|' inf
printf '%f|' 1e-999
printf '%f|' -1e999
printf '%g|' 0
echo
