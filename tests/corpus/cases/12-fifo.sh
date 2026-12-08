# a named pipe is opened like a file, blocking until a writer appears.
mkfifo p
( printf 'through the pipe\n' > p ) &
cat p
wait
