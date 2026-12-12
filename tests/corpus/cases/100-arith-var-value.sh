# A variable's value in $(( )) is a number, not an expression, as in dash:
# a bad one is `Illegal number`, fatal with status 2. The text of an
# expansion ($y) is still an expression, and an unset variable is 0.
y=5; echo $((y+1)) $((y*2))
y=" 12 "; echo $((y))
y="010"; echo $((y))
y="0b101"; echo $((y))
y="1+2"; echo $(( $y ))
unset y; echo $((y+1))
x=3; y="x+1"
echo $((y))
echo never
