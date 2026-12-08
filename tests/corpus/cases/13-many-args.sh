# many arguments and a long line survive the hop to the machine.
set -- $(seq 1 300)
echo "$#"
echo "$1 $150 $300"
# POSIX printf has no %0.s trick: pad with a loop so every sh agrees.
long=
i=0
while [ "$i" -lt 2000 ]; do
	long="${long}x"
	i=$((i + 1))
done
printf '%s\n' "$long" | wc -c
