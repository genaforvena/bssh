# "$@" expands to one word per argument (none when empty), "$*" to one word
# joined by IFS.
set --
echo "count=$#"
for a in "$@"; do echo "got $a"; done
printf 'at[%s]' "$@"
echo
printf 'star[%s]' "$*"
echo
set -- "a b" c ""
echo "count=$#"
printf 'at[%s]' "$@"
echo
printf 'star[%s]' "$*"
echo
IFS=:
printf 'star-ifs[%s]' "$*"
echo
for a in "$@"; do echo "loop[$a]"; done
for a in $*; do echo "split[$a]"; done
