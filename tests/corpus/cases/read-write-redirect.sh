# `<>` on a descriptor: `0<>file` (or a bare `<>file`) opens for reading and
# writing on stdin, and `1<>file` on stdout. dash and busybox ash accept both;
# bssh used to reject a `<>` without an explicit descriptor number with
# `unhandled redirect op: <>`, status 1, though `exec 3<>file` worked.
#
# Moved from known-divergence when bssh matched sh (2026-12-14).
echo hi > rw.txt
cat 0<>rw.txt
echo "st=$?"
cat <>rw.txt
echo "st=$?"
echo xy 1<>rw.txt
cat rw.txt
rm -f rw.txt
