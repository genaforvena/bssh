# noclobber (set -C) and the >| override: a plain > to an existing file fails
# and leaves it alone; >| overwrites it; set +C turns the check off again.
# The exit status of the failed redirect differs between shells, so only the
# file contents are compared.
set -C
echo a > f.txt
echo b > f.txt 2>/dev/null
cat f.txt
echo c >| f.txt
cat f.txt
set +C
echo d > f.txt
cat f.txt
# In noclobber mode > to a new file still works.
echo e > g.txt
cat g.txt
