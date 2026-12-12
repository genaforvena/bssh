# A binary number: 0b or 0B followed by 0 and 1. dash reads it as base 2,
# in a variable's value and in the expression itself, and it mixes with
# the other bases. bssh said "0b101: value too great for base" for the
# literal and read only the variable form.
y=0b101; echo $((y))
x="0b11"; echo $((x + 1))
echo $(( 0b101 ))
echo $(( 0b101 + 0x10 ))
echo $(( 0B11 ))
echo $(( -0b11 ))
echo $(( 010 + 0b1 ))
