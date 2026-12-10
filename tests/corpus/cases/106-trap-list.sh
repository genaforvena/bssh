# trap's listing can be read back: eval "$(trap)" keeps the same traps.
# A callback keeps its own quoting, so the variable is expanded when the trap
# runs, not when the listing is evaluated. (The exact quoting differs between
# shells, so only the behaviour after the round trip is compared.)
trap 'echo "v=$v"' TERM
v=one
eval "$(trap)"
v=two
kill -TERM $$
echo after
# A trap set inside a function is listed at the top level too.
f() { trap 'echo "f=$v"' INT; }
f
eval "$(trap)"
v=three
kill -INT $$
echo end
