# . FILE a b: dash gives the sourced file no positional parameters, bssh does
# (it passes a b as $1 $2 and keeps the caller's $#).
# Measured 2026-12-21 at HEAD 340fc8b, dash 0.5.12, one-machine network.
#
#   dash dot-args.sh              # in lib:   0
#   bssh alpha.net dot-args.sh    # in lib: a b 2
#
# POSIX gives . its arguments as positional parameters, as bssh does; dash
# does not. Which the corpus follows is a builder decision, so this stays
# recorded rather than asserted.
echo 'echo "in lib: $1 $2 $#"' > lib.src
set -- x
. ./lib.src a b
echo "after: $1 $#"
