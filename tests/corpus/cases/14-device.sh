# /dev/null and /dev/zero are the machine's own devices.
echo hidden > /dev/null
cat /dev/null
dd if=/dev/zero bs=1 count=4 2>/dev/null | wc -c
