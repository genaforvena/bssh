# A pipeline runs each side in a subshell: i changes inside the while, not after.
i=0
printf 'a\nb\nc\n' | while read -r x; do i=$((i + 1)); echo "$x:$i"; done
echo "outer i=$i"
# case alternatives, including a | b and *.
case x in
a | b) echo ab ;;
x) echo x ;;
*) echo star ;;
esac
case zz in
a | b) echo ab ;;
x) echo x ;;
*) echo star ;;
esac
# a function shifts its own arguments and returns a status of its choosing.
f() {
	local v=1
	shift
	echo "args:$#:$*:$v"
	return 3
}
f one two three
echo "status=$?"
