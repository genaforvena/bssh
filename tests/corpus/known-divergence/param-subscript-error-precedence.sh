#!/bin/sh
# Error precedence: when the line has a second syntax error after a failed
# subscript, dash's scanner reads the whole ${...} first and reports what it
# meets (another unclosed expansion, an unterminated quote, an unclosed
# $(, a `)`), while bssh reports the subscript's failure as `Bad
# substitution` straight away. Both exit 2 with nothing on stdout, so only
# the stderr text differs. Measured 2026-12-18 at HEAD 01992ea (dash 0.5.12,
# one-machine network); the file and line:col prefixes are left off.
#
#   echo ${a[1}${b    dash: Syntax error: Missing '}'
#                     bssh: Bad substitution
#   echo ${a[1}"      dash: Syntax error: Unterminated quoted string
#                     bssh: Bad substitution
#   echo ${a[1}$(     dash: Syntax error: end of file unexpected (expecting ")")
#                     bssh: Bad substitution
#   echo ${a[(]})}    dash: Syntax error: ")" unexpected
#                     bssh: Bad substitution
#
# The plain cases match and stay in the row tests: `${a[1}` is `Bad
# substitution` in both, and an unclosed subscript at end of input is
# `Syntax error: Missing '}'` in both.
#
# Each case is in a subshell with eval: a syntax error is fatal, and dash's
# scan of an unclosed ${ runs past the line, so unwrapped cases would hide
# each other.
#
#   dash param-subscript-error-precedence.sh
#   bssh net param-subscript-error-precedence.sh
( eval 'echo ${a[1}${b' )
( eval 'echo ${a[1}"' )
( eval 'echo ${a[1}$(' )
( eval 'echo ${a[(]})}' )
