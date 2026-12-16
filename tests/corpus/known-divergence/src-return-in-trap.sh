# A `return` in a sourced file called from a trap body ends the trap body,
# as in dash: no statement of the file or the trap runs after it.
trap '. ./src-return-in-trap.src; echo trap-after' EXIT
echo body
