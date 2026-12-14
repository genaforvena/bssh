#!/bin/sh
# Arithmetic errors where bssh and dash disagree around a `?:` arm,
# measured 2026-12-14 at HEAD 15e62ee with dash 0.5.12. dash's cond() reads
# the true arm with assignment() and only then checks for the colon, so the
# whole true arm is parsed (and a comma in it swallows everything up to the
# colon), and the false arm is read even when the condition is true. bssh
# evaluates only the arm it takes and words errors from the evaluator.
#
#   $(( 1 ? 2 , (3) : 4 ))   dash: expecting ':': " 1 ? 2 , (3) : 4 "  (2)
#                           bssh: the same (2) -- a comma in the true arm
#   $(( 1 ? 2 , 3 : @ ))     dash: expecting ':': " 1 ? 2 , 3 : @ "  (2)
#                           bssh: the same (2)
#   $(( 1 ? 2 : @ ))        dash: expecting primary: " 1 ? 2 : @ "  (2)
#                           bssh: prints 2 (0)
#   $(( x[1] ? @ : 2 ))     dash: expecting EOF: " x[1] ? @ : 2 "  (2)
#                           bssh: prints 2 (0), x unset
#   $(( 1 ? 2 , @ : 4 ))     dash: expecting ':': " 1 ? 2 , @ : 4 "  (2)
#                           bssh: the same (2) since 1e4deef
#   $(( 1 ? 2 , 3 : 4 @ ))   dash: expecting ':': " 1 ? 2 , 3 : 4 @ "  (2)
#                           bssh: expecting EOF: " 1 ? 2 , 3 : 4 @ "  (2)
#   $(( 1 ? @ : 3 ))        dash: expecting primary: " 1 ? @ : 3 "  (2)
#                           bssh: expecting ':': " 1 ? @ : 3 "  (2) since 4af00b1
#
# Every dash line exits 2, so run them one at a time to compare. bssh's own
# errors are fatal too: the lines whose bssh run errors are last, so the
# others run first.
echo $(( 1 ? 2 , (3) : 4 ))
echo $(( 1 ? 2 , 3 : @ ))
echo $(( 1 ? 2 : @ ))
x=
echo $(( x[1] ? @ : 2 ))
echo $(( 1 ? 2 , @ : 4 ))
echo $(( 1 ? 2 , 3 : 4 @ ))
echo $(( 1 ? @ : 3 ))
