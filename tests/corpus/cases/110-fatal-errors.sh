# Fatal errors exit a non-interactive shell (POSIX): a special-builtin
# error, an expansion error, or a failed assignment stops the script, so
# nothing after it runs. Each case runs in a subshell and prints only
# whether the shell-after line ran, because shells disagree on the fatal
# exit code itself (sh 2, bash --posix 1 for some) while agreeing on fatality;
# run.sh compares stdout and the script's own exit status byte for byte.
# Inside the subshell a marker after the error proves continuation: its
# absence is the behaviour pinned. The codes themselves are pinned in
# internal/session/fatal_test.go, where they differ from sh's.
# `set -o badname` is not here: bssh (like dash, bash --posix and POSIX)
# makes a special builtin's error fatal, while busybox ash, the sh in the
# alpine test container, prints the error and carries on
# (tests/corpus/known-divergence/set-bad-option-name.sh).
( exit abc; echo after ) 2>/dev/null
echo "exit-abc done"
( set -Z; echo after ) 2>/dev/null
echo "set-Z done"
( . /nonexist_xyz.sh; echo after ) 2>/dev/null
echo "dot done"
( return 3; echo after ) 2>/dev/null
echo "return done"
( readonly x=1; x=2; echo after ) 2>/dev/null
echo "readonly done"
( readonly x=1; x=2 echo hi; echo after ) 2>/dev/null
echo "readonly-prefix done"
( echo $((1/0)); echo after ) 2>/dev/null
echo "divzero done"
( export -Z; echo after ) 2>/dev/null
echo "export-Z done"
( eval "("; echo after ) 2>/dev/null
echo "eval-parse done"
# A return from a sourced file is not an error: the line after the dot runs.
( printf 'svar=set\nreturn 2\n' >inc110.sh; . ./inc110.sh; echo "dot-return $svar" ) 2>/dev/null
# Non-fatal neighbours still continue.
false
echo "false rc=$?"
f() { return 3; }
f
echo "func rc=$?"
echo done
