# `return` and `exit` inside a trap body end the body, and the status is
# handled as the trap's: in an EXIT trap a `return` does not change the
# shell's status (dash keeps the script's own), while `exit` wins; in a
# signal trap both end the shell with their status. bssh used to run the
# rest of the body and lose the status.
trap "return 5; echo after-return" EXIT
echo body
