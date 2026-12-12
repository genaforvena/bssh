# An `exit` inside an EXIT trap keeps its own status, as in sh, and a nested
# EXIT trap set inside it does not run again. bssh used to restore the
# pre-trap status, so the trap's exit was lost.
trap 'trap "echo inner" EXIT' EXIT
trap 'exit 4' EXIT
exit 0
