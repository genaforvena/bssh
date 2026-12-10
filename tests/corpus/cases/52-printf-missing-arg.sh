
# printf: a whitespace-only argument errors (status=1, prints 0).
# Busybox ash (alpine, busybox 1.37) diverges on every line that used to be
# in this case: missing/empty %d and %x and %f print 0 with status 1 where
# dash/bash/bssh print 0 with status 0; a whitespace-only %d is 'invalid
# number' status 1 in ash too but prints 0 with status 1 in dash too --
# except here, where all three print 0 status 1, and that line stays; the
# %f-with-no-argument line (0.000000 status 0 in dash/bash/bssh, status 1
# in ash) is omitted. %5d with no argument diverges the same way.
printf '%d\n' '   '; echo "status=$?"
