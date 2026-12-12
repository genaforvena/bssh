f() { :; }
hash
echo rc=$?
hash echo cd f
echo rc=$?
hash nosuchcmd
echo rc=$?
hash echo nosuchcmd cd
echo rc=$?
hash -r
echo rc=$?
