#!/bin/sh
# A single-quoted word in an arithmetic expression: dash's arithmetic lexer
# reads the quote as a token that starts no primary, so `$(( '1' ))` is
# `arithmetic expression: expecting primary: " '1' "`, exit 2, whatever the
# quotes hold (`'1 + 2'`, `'x'`). A double-quoted word agrees with bssh
# already (`$(( "1" ))` is expecting primary in both), and so does an empty
# one (`$(( '' ))`), which bssh also rejects. bssh expands a single-quoted
# word as plain text and evaluates it: `'1'` is 1, `'1 + 2'` is 3, `'x'` is 0
# (x=7 gives 7), and `1 + '2'` is 3 where dash rejects the whole expression
# before evaluating anything. Design rule 5 says bssh follows sh, so this is
# a divergence until bssh rejects a quoted arithmetic word.
#
#   sh arith-quoted-word.sh
#   bssh net arith-quoted-word.sh
#
# dash 0.5.12: every line exits 2, so only the first runs; run them one at a
# time. bssh at HEAD 64e8cd3: 1, 3, 0.
echo $(( '1' ))
echo $(( '1 + 2' ))
echo $(( 'x' ))
