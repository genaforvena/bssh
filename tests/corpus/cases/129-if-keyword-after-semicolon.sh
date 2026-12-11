# A reserved word after another statement on the same line: dash and
# bash --posix both run `echo a; if ...` and `echo a; for ...`, and so does
# bssh. From the positions recorded in known-divergence/if-keyword-position.sh;
# the `x=1 if ...` one stays there because bssh's message and status differ.
echo hi | if read x; then echo "got:$x"; fi
echo "rc=$?"
! if true; then echo n; fi
echo "rc=$?"
if true; then :; elif if true; then echo nested; fi; then echo e; fi
echo "rc=$?"
echo a; if true; then echo b; fi
echo "rc=$?"
echo a; for i in 1; do echo c; done
echo "rc=$?"
