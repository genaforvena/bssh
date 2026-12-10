# Command substitution: trailing newlines are stripped, none are added,
# status is the command's, nesting and a heredoc inside work.
v=$(printf 'a\nb\n\n\n')
echo "[$v]"
echo "[$(printf '')]"
echo "[$(echo)]"
echo "[$(printf '%s\n' one two three)]"
x=$(echo hi; exit 4)
echo "$x $?"
echo $(( $(echo 3) + 4 ))
n=$(cat <<INNER
heredoc in cmdsub
INNER
)
echo "[$n]"
y=$(echo $(echo deep))
echo "$y"
