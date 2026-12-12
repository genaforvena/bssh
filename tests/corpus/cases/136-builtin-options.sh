#!/bin/sh
# A bad option to a builtin is dash's "Illegal option -X", status 2, and
# not fatal: the script carries on. pwd takes -L/-P only, cd -L/-P only,
# umask -S only. bssh used to say `invalid option "-X"` and accepted bash's
# umask -p and jobs -n (recorded in known-divergence/builtin-p-options.sh
# and README; bash itself still takes them).
umask -9; echo st=$?
umask -S; echo st=$?
read -9 </dev/null; echo st=$?
unset -9; echo st=$?
wait -9; echo st=$?
jobs -9; echo st=$?
command -9; echo st=$?
pwd -p; echo st=$?
cd -x /; echo st=$?
cd -L /; echo st=$?
cd -P /; echo st=$?
echo after
# read takes only -r and -p (dash's): -p names the prompt, used only at a
# terminal, and the other bash options (-s -a -n -N -d -t) are Illegal.
printf 'v\n' | { read -p 'p: ' x; echo "[$x]"; }
printf 'v\n' | { read -r x; echo "[$x]"; }
read -p; echo st=$?
read -p P; echo st=$?
read -s x </dev/null; echo st=$?
read -a x </dev/null; echo st=$?
