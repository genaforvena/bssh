# exec keeps a descriptor above 2, and N>&N / N<&N copy it. A descriptor a
# plain command opens is only for that command.
exec 3> h
echo via-3 >&3
exec 3>&-
cat h
printf 'abcdef' > rw
exec 4<> rw
read line <&4
echo "read: $line"
printf 'XY' >&4
exec 4>&-
cat rw
echo
# Not exec: descriptor 5 is gone once the command is done.
echo one 5> five
exec 5>&- 2>/dev/null || true
cat five
echo two 5>&1
echo still-two
