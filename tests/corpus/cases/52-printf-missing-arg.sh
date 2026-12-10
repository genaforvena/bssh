# printf with no argument or an empty argument for a numeric conversion is 0
# with status 0 (only a non-empty argument that does not parse sets status 1);
# a whitespace-only argument is the error case, because nothing converts.
printf '%d\n'; echo "status=$?"
printf '%d\n' ''; echo "status=$?"
printf '%x\n' ''; echo "status=$?"
printf '%f\n'; echo "status=$?"
printf '%d\n' '   '; echo "status=$?"
printf '%5d|\n'; echo "status=$?"
