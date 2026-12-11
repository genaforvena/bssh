# kill -l with a number prints the signal's name, including the 128+n form
# of a signal death. Only numbers every shell agrees on are here: 16 and 29
# have platform names, the real-time range is named differently by ash, and
# an invalid number's status differs between shells (all pinned in Go tests).
kill -l 1
kill -l 9
kill -l 10
kill -l 15
# One number at a time: dash prints only the first of several, bash and ash
# print each.
kill -l 129
kill -l 130
kill -l 143
