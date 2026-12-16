# OPTIND is a special variable the shell keeps numeric: assigning a bad
# number to it or making it readonly is the shell's own error, not a
# command's -- a fatal one in a script, exit 2. Each error runs in a subshell
# so the rest is reached, and its status is printed after the subshell exits;
# stderr goes to a file whose "<shell>: LINE: " prefix is cut, so only the
# wording is compared. The owner's log shows `readonly: Illegal number: x`
# (stumble dbe90b15).
# Measured 2026-12-16: dash 0.5.12, dash 0.5.13.5 (alpine's, row 2.1's
# reference in CI) and bssh agree on this line. The two dashes disagree on
# `OPTIND=x` and `unset OPTIND` -- 0.5.13.5 accepts both, 0.5.12 makes them
# fatal `Illegal number` errors that bssh follows (covered by
# TestOptindErrorsMatchDash) -- so those lines are not here. bash --posix
# differs too (readonly stops it at once with "readonly variable", exit 1),
# hence .no-sanity.
( readonly OPTIND; OPTIND=1 ) 2>e; echo "readonly done $?"; sed 's/^[^:]*: [^:]*: //' e
echo done
