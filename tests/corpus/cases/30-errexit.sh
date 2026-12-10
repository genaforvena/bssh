# set -e: stops at a failing simple command, but not at one whose status is
# tested by if, while, && or ||. A compound command whose status is tested (a
# subshell after `||`, for instance) ignores set -e inside it; see
# 31-errexit-tested-subshell for that exception inside a subshell.
( set -e; echo one; false; echo unreachable ); echo "after: $?"
( set -e; if false; then echo no; fi; echo after-if )
( set -e; false || echo recovered; echo after-or )
( set -e; while false; do echo no; done; echo after-while )
( set -e; echo before; false && echo no; echo after-and ) || echo "and stopped: $?"
( set -e; echo x; ! true; echo after-bang )
