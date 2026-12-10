# for over "$@" (quoted, empty) and $* (unquoted, under a changed IFS).
set -- one "two three" four
for a in "$@"; do echo "[$a]"; done
for a in $*; do echo "<$a>"; done
IFS=:
for a in $*; do echo "{$a}"; done
unset IFS
set --
for a in "$@"; do echo never; done
echo "empty: $#"
f() { for a in "$@"; do echo "f:$a"; done; }
f x "y z"
