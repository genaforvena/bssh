#!/bin/sh
# Bash-only builtins bssh keeps from mvdan's interpreter: dash has no such
# command, so it says `NAME: not found` (status 127), while bssh runs the
# builtin and some of them only say `NAME: unsupported builtin` (status 2).
# `history` is no longer here: it now lists the shell's own history list.
#
#   sh bash-only-builtins.sh
#   bssh net bash-only-builtins.sh
#
# Measured 2026-12-22 at HEAD bf06c15 (dash 0.5.12, one-machine alpha.net):
# every name below is 127 in dash. In bssh: bind, caller, compgen, complete,
# compopt, fc, logout and suspend are 2 with the "unsupported
# builtin" line; disown is 2 with "No current job"; shopt and dirs are 0;
# pushd and popd are 1. `history` lists the shell's own list (0).
# `mapfile`/`readarray` and `enable`/`help` do real work, so they are not
# listed (the corpus also has mapfile in bash-only-syntax.sh).
#
# Kept here, not in cases/: bssh deliberately implements bash's builtins
# (design: mvdan.cc/sh as the shell, known-divergence/set-options.sh keeps
# shopt for the same reason), so this records the family rather than a bug:
# only the "unsupported builtin" wording and status are bssh's own, where
# dash's is the plain command-not-found.
for b in bind caller compgen complete compopt fc logout suspend; do
	"$b" >/dev/null 2>&1
	echo "$b=$?"
done
disown >/dev/null 2>&1
echo "disown=$?"
shopt >/dev/null 2>&1
echo "shopt=$?"
dirs >/dev/null 2>&1
echo "dirs=$?"
pushd >/dev/null 2>&1
echo "pushd=$?"
popd >/dev/null 2>&1
echo "popd=$?"
