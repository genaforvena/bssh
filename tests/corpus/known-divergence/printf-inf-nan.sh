#!/bin/sh
# printf %f/%e/%g of inf or nan: sh and bash --posix both print inf/-inf/nan
# (uppercase NAN/INF for %F/%E/%G) with C padding to the field width.
# bssh passes the value to Go fmt, which spells +Inf, -Inf, NaN, pads to the
# same width, and rejects -nan as a bad number. Inputs like 1e999 overflow to
# inf in both shells too (dash exits 1, bash 0, so status is not pinned here).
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
printf '%g|' 0
echo
