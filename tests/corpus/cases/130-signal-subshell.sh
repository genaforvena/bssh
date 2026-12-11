# A signal sent to the shell's own $$ from a subshell reaches the shell: it
# is one process, so the trap runs at the statement boundary, and an untrapped
# fatal signal ends it with 128+n. The $$ is the same in the subshell as here.
trap 'echo got-term' TERM
echo start
( sleep 0.3; kill -TERM $$ ) &
wait
echo after-term
trap - TERM
( sleep 0.3; kill -TERM $$ ) &
wait
echo not-reached
