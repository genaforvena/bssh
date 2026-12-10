# Arithmetic: C bases, precedence, comparisons, ternary, assignment ops.
echo $((0x10)) $((010))
i=5
echo $((i += 1)) $i $((i *= 2)) $i
echo $((1 + 2 * 3)) $(((1 + 2) * 3))
echo $((1 < 2)) $((2 < 1))
echo $((1 ? 2 : 3)) $((0 ? 2 : 3))
x=3
x=$((x + 4))
echo $x $((x % 5)) $((x / 2))
echo $((1 == 1)) $((1 != 1)) $((3 >= 3)) $((2 && 0)) $((0 || 4))
