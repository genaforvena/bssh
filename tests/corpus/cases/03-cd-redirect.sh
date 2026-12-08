mkdir -p d/e
cd d/e
printf 'one\n' > f
printf 'two\n' >> f
cat f
cd ..
cat e/f
wc -c < e/f
