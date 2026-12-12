# Interleaving of stdout and stderr when both go to one descriptor.
# The swap is a child's stderr against the interpreter's stdout, not the
# interpreter's own writes: bssh's echo e >&2; echo o keeps its order
# (0 of 30 runs swapped), while sh -c "echo e >&2; echo o" is swapped in
# 30 of 30, as is sh FILE with the file below. Each stream keeps its own
# order.
#   bssh home sh -c 'echo e >&2; echo o' > out 2>&1
#   sh -c 'echo e >&2; echo o' > out 2>&1
#   sh:   e
#         o
#   bssh: o
#         e
sh -c 'echo e >&2; echo o'
