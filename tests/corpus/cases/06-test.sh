if [ -z "" ] && [ -n x ]; then echo yes; fi
[ 3 -gt 2 ] && echo gt
[ -e /nonexistent ] || echo absent
test ! -f nowhere && echo notfile
[ "a" = "a" ] && echo eq
[ "a" != "b" ] && echo ne
