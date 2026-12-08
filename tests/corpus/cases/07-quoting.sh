x='a b'
printf '<%s>\n' "$x"
printf '<%s>\n' $x
echo "double $x"
echo 'single $x'
echo "escaped \"quote\" and \$x"
printf '%s\n' "tab	inside"
