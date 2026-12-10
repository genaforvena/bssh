# IFS splits fields for read, $* and unquoted expansion; $@ stays separate.
IFS=:
read a b c <<'EOF'
one:two:three:four
EOF
echo "[$a][$b][$c]"
read a b <<'EOF'
one:
EOF
echo "[$a][$b]"
unset IFS
read x <<'EOF'
   lead and trail   
EOF
echo "[$x]"
set -- a b c
IFS=-
echo "$*"
echo "$@"
printf '[%s]' "$*"
echo
printf '[%s]' "$@"
echo
IFS=' '
v="  a   b  "
for w in $v; do echo "<$w>"; done
