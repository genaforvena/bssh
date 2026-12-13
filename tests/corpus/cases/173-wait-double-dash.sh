# wait takes `--` as the end of its options, as dash does: `wait --` with
# nothing after it waits for every job (status 0), and the word after it is
# an operand, not an option. bssh's wait bails out on the first `--` with
# `wait: Illegal number: --`, status 2, so this fails without the fix.
#
# dash 0.5.12 and bash --posix agree on these two lines:
#   wait --;        rc=0
#   wait -- 999999; rc=127 (a number that is not a child: silent)
# They disagree on `wait -- -1` and `wait -- --` (dash 2, bash 1), so those
# stay out of this case.
wait --
echo "rc=$?"
wait -- 999999
echo "rc=$?"
