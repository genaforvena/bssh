# `.` runs the file in the current shell: variables, function definitions and
# return from a sourced file.
cat > inc.sh <<'INNER'
svar=set
incfn() { echo "from incfn"; }
return 2
echo never
INNER
. ./inc.sh
echo "status: $? svar=$svar"
incfn
cat > inc2.sh <<'INNER'
x=changed
INNER
x=orig
. ./inc2.sh
echo "x=$x"
