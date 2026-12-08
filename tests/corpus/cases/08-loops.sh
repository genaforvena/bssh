for i in 1 2 3; do echo for$i; done
i=0
while [ $i -lt 3 ]; do
	i=$((i + 1))
	echo w$i
done
i=0
until [ $i -ge 2 ]; do
	i=$((i + 1))
	echo u$i
done
for v in; do echo never; done
for i in 1 2 3 4; do
	[ $i = 2 ] && continue
	[ $i = 4 ] && break
	echo c$i
done
