# printf: field width on %c, and an argument that is not fully a number.
# Both sh implementations (dash and bash --posix) pad %c, and both print what
# they could parse of a bad number, warn, and make printf exit 1.
printf '%3c|\n' x
printf '%-3c|\n' x
printf '%d\n' abc; echo "status=$?"
printf '%d\n' 12x; echo "status=$?"
printf '%f\n' abc; echo "status=$?"
printf '%d\n' -- 5; echo "status=$?"
