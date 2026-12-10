# Redirections: order matters, and a redirect to /dev/null affects only what
# comes after it. (exec 3> and N>&N are not supported under bssh today; see
# ../known-divergence/exec-fd.sh.)
echo out-a > f
echo out-b >> f
{ echo out-c; echo err-c >&2; } >> f 2>&1
cat f
echo "---"
{ echo out-d; echo err-d >&2; } 2>&1 > g
echo "g has:"
cat g
echo "---"
echo hidden 2>&1 1>/dev/null
echo "---"
{ echo x1; echo x2; } >/dev/null 2>&1
echo "---"
echo to-file > h
cat < h
cat < h >> h2
cat h2
echo "done"
