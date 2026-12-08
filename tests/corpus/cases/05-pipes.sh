printf 'b\na\nc\na\n' | sort | uniq -c
printf 'x\ny\n' | while read -r l; do echo "<$l>"; done
echo hi | cat | cat
