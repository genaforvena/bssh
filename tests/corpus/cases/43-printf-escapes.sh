# printf formats and escapes; echo keeps backslashes when the shell says so
# (dash's echo interprets them, so backslash text is checked with printf).
printf '%s|%d|%05d|%-5s|%c\n' str 42 42 ab x
printf '%b\n' 'tab\there\nnewline'
printf '%s\n' '%d is literal'
printf 'x%sy\n'
printf '%3s|%-3s|\n' a b
echo -n no-newline
printf '\n'
printf '%s\n' 'a\tb'
printf '%d\n' "'A"
printf '%o %x %X\n' 8 255 255
printf '%%\n'
