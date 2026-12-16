# An `exit` inside an EXIT trap ends the body and its status wins, as in sh:
# bssh used to run the rest of the body and keep the script's status.
trap "exit 4; echo after-exit" EXIT
echo body
