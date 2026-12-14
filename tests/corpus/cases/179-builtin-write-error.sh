# A builtin's write that fails after the open: /dev/full accepts the open and
# every write is ENOSPC. dash reports `NAME: I/O error` and the builtin exits
# 1, for stdout, for a descriptor above 2, for a group redirect and inside
# $(...); bssh used to drop the error and report 0. A later builtin starts
# clean (the failed echo does not fail the pwd).
printf x > /dev/full; echo "printf-full=$?"
echo y > /dev/full; echo "echo-full=$?"
exec 3>/dev/full
echo z >&3; echo "exec3-full=$?"
exec 3>&-
{ echo a; } > /dev/full; echo "group-full=$?"
x=$(printf y > /dev/full); echo "cmdsub-full=$?"
echo hi > /dev/full; pwd >/dev/null; echo "after=$?"
