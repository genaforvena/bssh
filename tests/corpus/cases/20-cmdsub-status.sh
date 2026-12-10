# A command substitution's status is its last command's, and the value it
# yields keeps quotes and trailing-newline trimming as in sh.
x=$(false)
echo "false=$?"
x=$(exit 3)
echo "exit3=$?"
out=$(echo "a 'b' c")
echo "$out"
y=$(printf 'one\ntwo\n\n\n')
printf '[%s]\n' "$y"
