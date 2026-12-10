# A numeric conversion reads a leading quote as a character constant: the
# argument's value is the next character's code ('A' or "A" is 65, 'z' is 122,
# '0' is 48), and a lone quote is 0. A non-empty argument that does not parse
# still sets status 1.
printf '%d\n' "'A'"
printf '%d\n' '"12"'
printf '%x\n' "'z'"
printf '%d\n' "'0"
printf '%d\n' "'"
printf '%d\n' '"'
printf '%d\n' "'"; echo "status=$?"
printf '%d\n' "'x"; echo "status=$?"
