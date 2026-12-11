#!/bin/sh
# Job-number reuse: after a job is waited for, sh gives the next background
# job the same number %1 again, so the second wait returns 4. bssh keeps the
# finished job listed and numbers the new one %2, so `wait %1` returns the
# old 3. dash and bash --posix both print rc=4; bssh prints rc=3.
(exit 3) & wait %1
(exit 4) & wait %1
echo rc=$?
