greet() {
	echo "hi $1"
	return 3
}
greet bob
echo "status $?"
outer() {
	inner() { echo nested; }
	inner
}
outer
inner
