# A `return` in a sourced file called from a trap body ends the file, as in
# dash, and the trap continues: no statement of the file runs after it, and
# the trap sees its status. bssh runs the rest of the file and the trap sees 0.
trap '. ./src-return-in-trap.src; echo "trap-after $?"' EXIT
echo body
