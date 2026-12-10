# set -u: an unset variable is an error, ${v-} and ${v:-} are not.
set -u
echo "${unset_ok-ok}" "${unset_ok:-ok2}"
x=
echo "${x-ok}"
set -- 
echo "${1-default}"
y=1
echo "$y"
