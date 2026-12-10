# read at end of input: nonzero, and the last partial line is still kept.
printf 'no-newline' > f
read -r line < f
echo "read=$? [$line]"
read -r line < /dev/null
echo "eof=$?"
# without -r a backslash joins lines and is removed.
printf 'a\\\nb\n' | { read l; echo "[$l]"; }
# read splits the last field over the rest of the line.
printf 'one two three four\n' | { read a b; echo "[$a][$b]"; }
