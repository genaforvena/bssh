# External sleep errors: missing operand and a bad interval both exit 1 and
# say so on stderr (via the external sleep, so bssh and sh agree byte for
# byte on stdout; stderr text like the smart quotes in 'abc' is not compared).
# The exit statuses are what is pinned here.
sleep 2>/dev/null
echo "missing rc=$?"
sleep abc 2>/dev/null
echo "bad rc=$?"
sleep 0
echo "zero rc=$?"
