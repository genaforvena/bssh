# set -e: the status of a pipeline is its last command, so this does not exit.
set -e
false | true
echo "pipe survived"
set +e
false
echo "false=$?"
# IFS splitting in for, saved and restored.
IFS=:
for p in a:b:c; do echo "[$p]"; done
IFS=' '
# ${x:-default} under set -u in a subshell.
(
	set -u
	echo "${unsetvar:-default}"
)
# a background job, waited for.
sleep 0.1 &
wait $!
echo "waited=$?"
# printf, arithmetic, and read from a heredoc.
printf '%s-%d\n' x 42
echo $((7 / 2)) $((7 % 2))
while read -r a b; do echo "got:$a:$b"; done <<X
1 two
3 four
X
# a glob that matches nothing stays literal.
echo /nonexistent-dir/*
