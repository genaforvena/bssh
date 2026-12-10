# An assignment prefix before a special builtin that runs in the current
# shell (`:`, `.`, `eval`) stays set afterwards, as POSIX says.
# Before a regular builtin, function or external command it is temporary.
x=old; x=new :; echo "colon: $x"
x=old; x=new . /dev/null; echo "dot: $x"
x=old; x=new eval ':'; echo "eval: $x"
x=old; x=new read y </dev/null; echo "read stays old: $x"
