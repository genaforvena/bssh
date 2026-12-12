# A variable whose value is not a number at all: dash says
# `Illegal number: abc` and exits 2, with nothing on stdout.
x=abc
echo $((x)); echo "st=$?"
