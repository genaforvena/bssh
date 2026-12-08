# positional parameters, shift and getopts behave as in sh.
set -- one 'two words' three
echo "$# [$1] [$2] [$3]"
shift
echo "$# [$1]"
shift 2
echo "$#"
set -- -a -b val rest
while getopts 'ab:' o; do
	echo "opt $o ${OPTARG:-}"
done
shift $((OPTIND - 1))
echo "left [$*]"
