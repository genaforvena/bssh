# until, break N and continue N, and a loop's status.
i=0
until [ "$i" -ge 3 ]; do echo "u$i"; i=$((i + 1)); done
for a in 1 2 3; do
  for b in x y z; do
    [ "$b" = y ] && continue 2
    [ "$a" = 3 ] && break 2
    echo "$a$b"
  done
done
echo "after"
for a in a b; do false; done
echo "loop-status: $?"
for a in; do :; done
echo "empty-loop: $?"
# The count is read like dash reads it: only the first operand counts
# (break 1 2 breaks once), and a count below 1 or not a number is an
# Illegal number, fatal with status 2.
for a in 1 2; do
  break 1 2
  echo "never"
done
echo "break-two: $?"
( for a in 1 2; do break 0; done ) 2>/dev/null
echo "break-zero: $?"
( for a in 1 2; do continue -1; done ) 2>/dev/null
echo "continue-neg: $?"
( for a in 1 2; do break x; done ) 2>/dev/null
echo "break-x: $?"
