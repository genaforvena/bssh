#!/bin/sh
# A relative PATH entry is searched. Found by breaker 2026-12-16 at HEAD
# c923397 (dash 0.5.12, bash --posix 5.2).
#
#   dash:       from-bin   st=0   (twice)
#   bash --posix: from-bin st=0   (twice)
#   bssh:       bssh: "tool": no command   st=127  (twice)
#
# hasExec (internal/session/exec.go) skips a PATH entry that is not absolute
# (`if !filepath.IsAbs(dir) { continue }`), so a name that is only in `.` or
# in `bin/` is not found on any member, not even this machine. A relative
# entry is resolved against the shell's current directory, which the handler
# has as hc.Dir, so the skip is a bug and not a decision.
#
# Also seen, and older than c923397: after `cd ..`, `./prog` is not found even
# though prog is in the new directory. The handler asks commandMachine with
# the shell's starting directory, not the current one (interp.HandlerCtx's
# Dir is the runner's start directory, and a `cd` builtin does not change
# it), so the "runs where your directory is" lookup looks in the wrong place.
# A path under /<member> is therefore found from the start directory only.
#
#   mkdir sub; cd sub; cd ..; ./prog    dash: runs   bssh: no command 127
mkdir -p bin
printf '#!/bin/sh\necho from-bin\n' > bin/tool
chmod +x bin/tool
PATH=bin:$PATH
tool
echo "st=$?"
cd bin
PATH=.:$PATH
tool
echo "st=$?"
