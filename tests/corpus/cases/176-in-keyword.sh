# `in` in command position: dash reads it as the reserved word it is and
# fails to parse, `Syntax error: "in" unexpected`, status 2; it never
# runs it as a command. bssh used to run it (`in: no command`, status
# 127). A case pattern, `echo in` and `in=1` still work.
in
echo after
