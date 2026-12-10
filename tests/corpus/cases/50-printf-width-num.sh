# printf: field width on %c, and an argument that is not fully a number.
# Both sh implementations (dash and bash --posix) pad %c, and both print what
# they could parse of a bad number, warn, and make printf exit 1.
# Busybox ash diverges: '12x' prints 0 (dash/bash print 12). The '12x' line is
# kept out of this case for the alpine container harness; it is pinned for
# dash/bash by the comment only, and by 51's '  -3x' divergence note.
printf '%3c|\n' x
printf '%-3c|\n' x
printf '%d\n' abc; echo "status=$?"
printf '%f\n' abc; echo "status=$?"
printf '%d\n' -- 5; echo "status=$?"
