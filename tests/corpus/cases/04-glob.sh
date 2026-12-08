mkdir g
: > g/b.txt
: > g/a.txt
: > g/c.md
echo g/*.txt
for f in g/*; do basename "$f"; done
echo g/*.none
rm g/*.txt
echo g/*.txt
