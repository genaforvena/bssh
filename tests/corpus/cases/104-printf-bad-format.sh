# A format the shell rejects: sh prints what was made before it, fails, and
# does not run the format again for the remaining arguments. The exit status
# itself differs between shells (dash 2, bash 1), so the case only pins the
# output and that it failed.
printf 'x%5%y\n' || echo "bad"
printf 'a%z' || echo "bad"
printf 'd%d%z\n' 5 || echo "bad"
printf '%5' || echo "bad"
printf '%%%' || echo "bad"
printf '%10%' || echo "bad"
printf '%' || echo "bad"
printf '%\n' || echo "bad"
echo after
