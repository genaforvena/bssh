#!/bin/sh
# A relative PATH entry is searched, from the shell's current directory.
# Found by breaker 2026-12-16 at HEAD c923397 (dash 0.5.12, bash --posix 5.2);
# fixed in #860.
#
# hasExec (internal/session/exec.go) skipped a PATH entry that was not
# absolute, so a name only in `.` or `bin/` was not found on any member, not
# even this machine: a relative entry is a directory of the shell's cwd.
# The running-here check also used exec.LookPath, which resolves against the
# process's directory, not the shell's, so `./prog` after a cd failed too.
#
#   dash, bash --posix: from-bin st=0 (twice), prog st=0
#   bssh before:        bssh: "tool": no command 127 (twice)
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
cd ..
mkdir -p sub
printf '#!/bin/sh\necho prog\n' > sub/prog
chmod +x sub/prog
cd sub
cd ..
./sub/prog
echo "st=$?"
