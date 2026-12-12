#!/bin/sh
# An unterminated quote at end of file: both shells exit 2 with nothing on
# stdout, but the message differs.
#
#   dash: FILE: 3: Syntax error: Unterminated quoted string
#   bssh: bssh: FILE:1:6: reached EOF without closing quote `"`
#
# bssh names the line and column where the quote opened; dash names the line
# where the parser gave up. The same shape holds for `'`.
#
#   sh unterminated-quote-wording.sh
#   bssh net unterminated-quote-wording.sh
echo "abc
echo next
