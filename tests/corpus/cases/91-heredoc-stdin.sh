while read -r l; do echo "[$l]"; done <<EOF2
a b
 c
EOF2
cat <<E | tr a-z A-Z
pipe me
E
