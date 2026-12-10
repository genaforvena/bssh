# printf takes -- as end of options: the next word is the format, even
# when it starts with a dash. Without a format after it, -- is the format.
printf -- 'x\n'
printf -- '%d\n' 5
printf -- '%s\n' a
printf -- -- 'x\n'
printf '%s\n' -- 'a'
