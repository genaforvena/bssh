# %b: an octal escape is \0dd -- three digits, the leading 0 included --
# so \0101 is 'A', and \08 is NUL followed by '8' (the 8 is not a digit).
# \101 keeps the same reading it always had: 'A' with no leading zero.
printf '%b\n' '\0101'
printf '%b\n' '\01010'
printf '%b\n' '\08' | od -An -c
printf '%b\n' '\101'
printf '%b\n' '\1011'
