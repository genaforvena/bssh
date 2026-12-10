# Descriptor table edges around exec: duplicating stdout and stderr, closing
# twice, reopening appended, a subshell's exec not persisting, and redirection
# order deciding where a message goes.
exec 3>&1
echo to-3 >&3
exec 4>&2
echo err-4 >&4 2>/dev/null
exec 3>&-
exec 3>&- 2>/dev/null || echo "close of closed fd failed"
# Reopen 3 for appending: both writes land in the file.
exec 3> app
echo one >&3
exec 3>&-
exec 3>> app
echo two >&3
exec 3>&-
cat app
# A subshell's exec changes do not leak out.
(exec 5> sub; echo inside >&5)
exec 5>&- 2>/dev/null || true
echo after >&5 2>/dev/null || echo "5 is closed outside"
# Redirection order: 2>&1 first sends stderr to the old stdout.
echo first 2>&1 1>/dev/null
echo second 1>/dev/null 2>&1
# stdin: two reads from the same kept descriptor advance.
printf 'a\nb\n' > in
exec 6< in
read x <&6
read y <&6
echo "$x-$y"
exec 6<&-
