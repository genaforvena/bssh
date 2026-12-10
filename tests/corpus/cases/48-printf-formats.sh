# printf format conversions: uppercase %X, %d of a quoted character (that
# character's numeric value), and a precision or a floating conversion,
# which Go's fmt spells differently from C unless the format is passed on.
printf '%X\n' 255
printf '%X\n' 0
printf '%d\n' "'A"
printf '%o\n' 8
printf '%x\n' 255
printf '%5s|\n' hi
printf '%.2s\n' abcdef
printf '%5.2f\n' 3.14159
printf '%f\n' 2.5
printf '%.3d\n' 7
printf '%e\n' 1234.5
printf '%g %G\n' 1234567 0.00001
printf '%10.4f|%-8.3e|%+d|% d|%#X\n' 3.14159 1234.5 5 5 255
printf '%5.2s|%05.1f|%-6d|\n' abcdef 2.34 7
printf '%f\n' "'A"
# A '*' width or precision comes from the arguments: a negative width pads
# on the right, a negative precision is as if omitted.
printf '%*d|\n' 5 3
printf '%-*d|\n' 5 3
printf '%*s|\n' -5 hi
printf '%.*s|\n' 2 abcdef
printf '%.*s|\n' -2 abcdef
printf '%*.*f|\n' 10 2 3.14159
