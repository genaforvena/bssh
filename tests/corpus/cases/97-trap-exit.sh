trap 'echo bye' EXIT
trap 'echo int' INT
echo body
( exit 3 ) || echo "caught $?"
