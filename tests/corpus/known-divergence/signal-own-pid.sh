# A signal sent to the shell's own $$ from inside the script (kill -TERM $$,
# from the script or a background child) is delivered to the shell: sh runs a
# trap at the next statement boundary, and an untrapped fatal signal ends it
# with 128+n. bssh neither runs the trap nor ends while a foreground command
# (wait, sleep) runs; only `kill` naming $$ as a builtin argument is handled.
#   bssh home 'trap "echo t" TERM; echo r; ( sleep 0.3; kill -TERM $$ ) & wait; echo a'
#   sh   -c 'trap "echo t" TERM; echo r; ( sleep 0.3; kill -TERM $$ ) & wait; echo a'
#   sh:   r / t / a
#   bssh: r / a
trap 'echo t' TERM
echo r
( sleep 0.3; kill -TERM $$ ) &
wait
echo a
