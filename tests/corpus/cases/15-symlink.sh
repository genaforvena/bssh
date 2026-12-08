# symlinks, relative and absolute, resolve like locally.
mkdir -p d/sub
echo target > d/sub/f
ln -s sub/f d/rel
ln -s "$PWD/d/sub/f" d/abs
cat d/rel d/abs
ln -s missing d/broken
cat d/broken 2>/dev/null || echo "broken refused"
test -L d/rel && echo "is a link"
