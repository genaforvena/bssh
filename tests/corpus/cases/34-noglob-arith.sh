# set -f stops globbing; arithmetic assignment shows in the variable.
set -f
echo /nonexistent/*
set +f
i=0
echo $((i = i + 3)) $i
echo $((i += 2)) $i
