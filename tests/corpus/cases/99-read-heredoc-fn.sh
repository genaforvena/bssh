# plain read eats backslashes, a backslash-newline continues a line;
# a here-doc's <<- strips leading tabs and a quoted delimiter expands nothing;
# functions return a status, a subshell's exit stays inside it.
printf 'a\\b c d\n' | { read x y; echo "plain[$x][$y]"; }
# (read -r is left out: dash and bash disagree on it before bssh is involved)
printf 'one\\\ntwo\n' | { read x; echo "cont[$x]"; }
printf 'no-newline' | { read x; echo "st=$? x=$x"; }
cat <<-END
	indented
		more
END
cat <<'END'
no $expand `here`
END
f() { echo "f:$1"; return 3; }
f a
echo "status=$?"
g() { g2; echo "after g2"; }
g2() { echo g2; }
g
( echo sub; exit 2 )
echo "sub status=$?"
x=$(printf 'a\n\n\n')
printf '[%s]\n' "$x"
