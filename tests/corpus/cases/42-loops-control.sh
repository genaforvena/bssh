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
