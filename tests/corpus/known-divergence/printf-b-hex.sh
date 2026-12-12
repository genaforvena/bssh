#!/bin/sh
# printf %b knows no \x hex escape: POSIX %b takes \\, \0ddd octal, \a \b \c
# \f \n \r \t \v, and anything else after a backslash is a literal backslash
# and the character.
#
# dash 0.5.12 (the corpus reference): keeps the text.
# bssh at HEAD edad142: turns \x41 into 'A', \x4 into raw 0x04, keeping the
# rest -- so a script printing a Windows path or a literal \x loses bytes.
#
# bssh: A|\004|A1  (od -c: A | 004 | A 1)
# sh:   \x41|\x4|\x411
printf '%b|' '\x41' '\x4' '\x411'
echo
