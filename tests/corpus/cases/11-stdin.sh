# stdin of the script is the caller's stdin, not the script file.
read line
echo "got [$line]"
while read -r more; do
	echo "more [$more]"
done
cat
