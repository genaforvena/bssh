v=hello.tar.gz
echo "${v%.*}" "${v%%.*}" "${v#*.}" "${v##*.}"
unset u
echo "${u:-def}" "${u+set}" "${#v}"
set -- a b c
echo "$#" "$*" "$@"
f() { local x=in; echo "$x"; }
x=out; f; echo "$x"
