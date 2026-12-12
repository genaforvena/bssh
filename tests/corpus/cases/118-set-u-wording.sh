# set -u wording for an unset parameter.
#
# Each error is fatal with exit 2, but bssh used to say bash's "x: unbound
# variable" with no script name or line, where dash says
# "FILE: 2: x: parameter not set" (it names the parameter and says whether
# it was unset or null, like ${x?}). The stderr text, the status and the
# prefix are pinned in TestParamErrorSaysWhy and TestFatalErrorsExit
# (internal/session/fatal_test.go). Here each runs in a subshell with stderr
# dropped, since bash --posix exits 1 at the first one, so the corpus keeps
# only the fatality and the partial output, which every sh agrees on.
set -u
x=
echo "${x}"
( echo "${nope:?}" ) 2>/dev/null
echo "colon error is fatal: $(( $? != 0 ))"
( echo "$nope" ) 2>/dev/null
echo "set -u error is fatal: $(( $? != 0 ))"
