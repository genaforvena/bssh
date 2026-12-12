#!/bin/sh
# `exit` with more than one argument: sh reads only the first, as with one
# argument. A number is the status, a bad one is "Illegal number" (2), and
# the extra words are ignored silently. bssh used to say `exit cannot take
# multiple arguments` with status 1 (bash's wording).
echo a; exit 1 2; echo b
