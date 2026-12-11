# trap ... 0 is trap ... EXIT: 0 is the null signal, and sh reads it as
# EXIT here. bssh used to reject it with "invalid signal specification",
# which broke the usual cleanup trap. `trap - 0` clears it again.
trap 'echo bye' 0
echo body
