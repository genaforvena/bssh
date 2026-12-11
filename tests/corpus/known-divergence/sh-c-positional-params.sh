# sh -c keeps the words after the command string as $0, $1, ...; bssh
# drops them, so a script that passes arguments this way reads them as
# empty. The joined command is parsed as shell text, and the extra words
# are not appended to it.
#   bssh home sh -c 'echo "0=$0 1=$1"' x y
#   sh -c 'echo "0=$0 1=$1"' x y
#   sh:   0=x 1=y
#   bssh: (nothing)
echo "0=$0 1=$1"
