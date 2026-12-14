#!/bin/sh
# printf's error prefix, message and output order for a bad argument or
# directive. dash:
#   printf: 12x: not completely converted   (prints 12 first) rc 1
#   printf: abc: expected numeric value     (prints 0 first)  rc 1
#   printf: missing format character       (%5)               rc 2
#   printf: %q: invalid directive                            rc 2
# bssh at HEAD 0cb629a prefixes nothing with "printf: ", says
# "%5: invalid directive" for a truncated format, and for `%d abc` writes
# the 0 before the message on the same stream instead of after it on
# stderr. The "printf: " prefix and the %5 wording are the message; the
# `%d abc` case is an output-order bug (the number must go to stdout only
# after the conversion is accepted, or before the error as dash does).
printf '%d\n' 12x; echo "rc=$?"
printf '%d\n' abc; echo "rc=$?"
printf '%5'; echo "rc=$?"
printf '%q' 1; echo "rc=$?"
