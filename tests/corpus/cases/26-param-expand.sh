# Parameter expansion operators: default, assign, plus, prefix and suffix
# trimming, percent forms and length.
unset u
echo "[${u-none}][${u:-colon}]"
echo "[${u:=assigned}][$u]"
echo "[${u+plus}]"
x=/a/b/c.txt
echo "${x#*/} ${x##*/} ${x%.*} ${x%%/*}"
echo "len=${#x}"
e=
echo "[${e-none}][${e:-colon}]"
n=42
echo "${n#4} ${n%2}"
set -- one two
echo "$# ${#1} ${#2}"
