# many arguments and a long line survive the hop to the machine.
set -- $(seq 1 300)
echo "$#"
echo "$1 $150 $300"
long=$(printf '%0.sx' $(seq 1 2000))
printf '%s\n' "$long" | wc -c
