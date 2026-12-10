# ${v#pat} ${v##pat} ${v%pat} ${v%%pat} ${#v} and the :- - :+ + := forms.
v=/a/b/c.txt
echo ${v#*/} ${v##*/} ${v%.*} ${v%%.*} ${#v}
u=
echo "[${u:-def}] [${u-def}] [${u:+set}] [${u+set}]"
u=val
echo "[${u:-def}] [${u:+alt}]"
unset u
echo "[${u:=assigned}] $u"
p=abcabc
echo "[${p#a*c}] [${p##a*c}] [${p%a*c}] [${p%%a*c}]"
q='a b'
echo "[${q}]" "[$q]"
