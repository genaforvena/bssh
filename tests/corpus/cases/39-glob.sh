# Globs are sorted, hidden files need an explicit dot, a class and a
# negation work, and set -f turns globbing off.
mkdir d
touch d/b d/a d/C d/z1 d/.hidden
echo d/*
echo d/.[!.]*
echo d/[a-c]
echo d/nomatch*
set -f
echo d/*
set +f
for f in d/*; do echo "loop: $f"; done
