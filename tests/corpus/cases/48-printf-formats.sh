# printf format conversions: uppercase %X, and %d of a quoted character, which
# is that character's numeric value.
printf '%X\n' 255
printf '%X\n' 0
printf '%d\n' "'A"
printf '%o\n' 8
printf '%x\n' 255
printf '%5s|\n' hi
