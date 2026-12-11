# CHLD for a foreground command: sh runs the CHLD trap before the next
# statement with $? set to the child's status, once per finished child.
# bssh ran it only for background jobs.
trap 'echo c-$?' CHLD
sh -c 'exit 3'
echo a
sh -c 'exit 0'
echo b
