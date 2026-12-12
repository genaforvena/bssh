# set -u wording for an unset parameter.
#
# Both exit 2, but bssh used to say bash's "x: unbound variable" with no
# script name or line, where dash says "FILE: 2: x: parameter not set" (it
# names the parameter and says whether it was unset or null, like ${x?}).
# The stderr text itself is pinned in TestParamErrorSaysWhy
# (internal/session/fatal_test.go); this case keeps the exit status and the
# partial output in the corpus.
set -u
x=
echo "${x}"
echo "${nope:?}"
echo "$nope"
