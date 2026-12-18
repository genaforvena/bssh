#!/bin/sh
# Parameter expansions dash rejects with `Bad substitution` (exit 2) and
# bssh expands: `${x^}`/`${x,}` (case conversion), `${x/[}`/`${x//}`
# (pattern replacement), and a bad index after `${x:N}`/`${x:...}`. Measured
# 2026-12-18 at HEAD 90c88ca (dash 0.5.12, one-machine network). Each runs in
# a subshell so the first fatal error does not hide the rest.
#
#   v=xYz
#   ${v^}    dash: Bad substitution (2)   bssh: XYz (0)
#   ${v^^}   dash: Bad substitution (2)   bssh: XYZ (0)
#   ${v,}    dash: Bad substitution (2)   bssh: xYz (0)
#   ${v,,}   dash: Bad substitution (2)   bssh: xyz (0)
#   ${v/[}   dash: Bad substitution (2)   bssh: xYz (0), pattern `[` unmatched
#   ${v//}   dash: Bad substitution (2)   bssh: xYz (0)
#   ${v:1[}  dash: Bad substitution (2)
#            bssh: ``[`` must follow a name like a[i] (2)
#   ${v:%%}  dash: Bad substitution (2)
#            bssh: ``%`` must follow an expression (2)
#
# ${v/[}` with no replacement is also in param-bad-substitution.sh (`${x/foo}`),
# which records bash's replace for a valid pattern; this script records the
# plain forms dash never has. Design rule 5 says bssh follows sh, so each is a
# divergence until bssh matches dash or the reference is chosen.
#
#   dash param-bash-case-fix.sh
#   bssh net param-bash-case-fix.sh
v=xYz
for e in '${v^}' '${v^^}' '${v,}' '${v,,}' '${v/[}' '${v//}' '${v:1[}' '${v:%%}'; do
  ( eval "echo \"$e\"" ) 2>/dev/null
  echo "st=$?"
done
