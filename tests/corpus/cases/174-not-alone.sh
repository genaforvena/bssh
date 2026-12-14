# `!` with no command after it: dash reads `!` as an ordinary word and words
# the next token generically, `Syntax error: TOKEN unexpected`, or
# `newline unexpected` once a newline is read. A stray token alone is a
# parse error in both shells with status 2, so only the last line's status
# is compared here (the corpus compares stdout and exit status).
! :
echo "rc=$?"
! true
echo "rc=$?"
