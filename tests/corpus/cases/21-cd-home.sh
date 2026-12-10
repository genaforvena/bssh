# cd with no argument goes HOME; cd - prints the old directory and returns there.
mkdir -p sub/deep
cd sub/deep || exit 1
echo "here=${PWD##*/}"
cd ..
echo "up=${PWD##*/}"
cd - >/dev/null
echo "back=${PWD##*/}"
cd
[ "$PWD" = "$HOME" ] && echo "home=yes"
