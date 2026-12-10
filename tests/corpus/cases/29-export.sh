# export: a child sees exported names, unexport hides them, unset removes.
V=plain
export E=exported
sh -c 'echo "child V=${V-unset} E=${E-unset}"'
E2=gone
export E2
unset E2
sh -c 'echo "child E2=${E2-unset}"'
export E=changed
sh -c 'echo "child E=$E"'
unset E
sh -c 'echo "child E=${E-unset}"'
env | grep -c '^E=' || true
