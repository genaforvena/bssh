#!/bin/sh
# Brace expansion is a bash extension: sh (dash and busybox ash) leaves
# `{a,b}` and `{1..3}` as literal text. bssh (mvdan interp, bash rules)
# expands them: `a b`, `xay xby`, `1 2 3`. Design rule 5 says bssh follows
# sh, so this stays a divergence until bssh stops expanding or the
# reference is chosen.
echo {a,b}
echo x{a,b}y
echo {1..3}
