# OPTIND is a special variable the shell keeps numeric: assigning a bad
# number to it, exporting it as one, or unsetting it is the shell's own
# error, not a command's -- a fatal one in a script, exit 2. Each error runs
# in a subshell so the rest is reached, and its status is printed after the
# subshell exits; stderr goes to a file whose "<shell>: LINE: " prefix is cut,
# so only the wording is compared. The owner's log shows `export: Illegal
# number: x` and `readonly: Illegal number: x` (stumbles 310e177f, dbe90b15).
# Measured 2026-12-16: dash 0.5.12 and bssh agree on every line. bash --posix
# differs (readonly stops it at once with "readonly variable", exit 1, and it
# accepts OPTIND=x), hence .no-sanity.
( readonly OPTIND; OPTIND=1 ) 2>e; echo "readonly done $?"; sed 's/^[^:]*: [^:]*: //' e
( OPTIND=x; export OPTIND ) 2>e; echo "export done $?"; sed 's/^[^:]*: [^:]*: //' e
( unset OPTIND ) 2>e; echo "unset done $?"; sed 's/^[^:]*: [^:]*: //' e
echo done
