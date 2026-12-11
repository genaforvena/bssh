# A command word on a line by itself is looked up by exec, but a word the
# shell's own grammar never treats as reserved there is not: dash runs
# `if true; then ...` and `for` even when another command precedes them on
# the same line (`echo a; if ...`), and only rejects `then`/`do`/`fi`
# themselves. bssh's parser rejects the opening `if`/`for` keyword in some
# positions that dash accepts, or accepts text dash rejects, because it
# parses the joined COMMAND line in a mode where a keyword after another
# statement is not reserved.
#
# This file records the positions checked so far. It is not a fix: the
# parser's reserved-word handling after a `;` needs the fix.

# 1. `if` at the start of a pipe element's second half is fine in both.
echo hi | if read x; then echo "got:$x"; fi
echo "rc=$?"

# 2. `!` before if: bssh runs it, dash exits 1 because the negated if is true.
! if true; then echo n; fi
echo "rc=$?"

# 3. an assignment before `if` is a syntax error in dash (2), a parse error
#    with a different message in bssh; both refuse, statuses differ.
x=1 if true; then echo a; fi
echo "rc=$?"

# 4. `elif if ...; then` is accepted by dash; bssh rejected it once and now
#    runs it: keep it here until it is checked into cases/ as equal.
if true; then :; elif if true; then echo nested; fi; then echo e; fi
echo "rc=$?"
