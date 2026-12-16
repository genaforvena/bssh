# A relative PATH entry is a directory of the shell's current directory, and
# the current directory follows `cd`: after `cd sub; cd ..` a `./prog` under
# sub is still found through the `.` entry, not through a stale directory.
mkdir sub
printf '#!/bin/sh\necho from-sub\n' > sub/prog
chmod +x sub/prog
PATH=.:$PATH
cd sub || exit 9
./prog
cd .. || exit 9
./sub/prog
echo st=$?
