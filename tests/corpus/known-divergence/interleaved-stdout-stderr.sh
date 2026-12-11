# Interleaving of stdout and stderr when both go to one descriptor.
# bssh's stdout write can reach the file after a stderr write that came
# later in the script; each stream keeps its own order. strace of bssh
# shows write(1, "A2\n") issued before the stderr write(2, "B1\n") the
# script made first.
#   bssh home sh FILE > out 2>&1
#   sh FILE > out 2>&1
# FILE: echo e >&2; echo o
#   sh:   e
#         o
#   bssh: o
#         e
echo e >&2
echo o
