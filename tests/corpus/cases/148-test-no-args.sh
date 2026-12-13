#!/bin/sh
# [ and test with no expression are false, status 1, as dash reads the empty
# argv: "no arguments" is the empty word. [ ! ] is one argument, "!", a
# non-empty word, so it is true, status 0.
[ ]
echo "bracket: $?"
test
echo "test: $?"
[ ! ]
echo "not: $?"
[ "" ]
echo "empty: $?"
