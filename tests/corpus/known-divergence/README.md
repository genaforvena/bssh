# Known divergences from `sh` under bssh

Scripts here are **not** run by `run.sh`: each one behaves differently under
bssh than under at least one of the reference shells, and is a reproducing
command for a shell bug, kept so the evidence stays in the repository until it
is fixed. Move one into `cases/` once bssh matches the reference. Not every one
is a bssh failure: see the measurement below for the ones where a reference
shell is the one that differs. `interleaved-stdout-stderr` (now cases/142) used to diverge
when a program bssh starts writes to stderr and the interpreter writes to
stdout, and the two share one descriptor (`>&1`); bssh's own builtin writes
keep their order.

`arith-dynamic-parse-wording.sh` (2026-12-17, HEAD `4c47364`, dash 0.5.12)
used to differ: a syntax error in an expression expanded from a variable was
dash's `expecting primary/EOF/')'` but bssh's `arithmetic syntax error in
expression`; both exit 2. The expander now maps (2026-12-17) the parser's
message with the same table as the literal `$(( ))` path, and breaker
re-measured it at HEAD `9ef92d1`: every probe agrees, so it moved to
`cases/` as the regression test.

`arith-assign-old-value.sh` (2026-12-17, HEAD `ea23af1`, dash 0.5.12) used to
differ: a compound assignment or increment whose old value is not a number
read a name as a variable to look up (`i=abc; abc=5; $(( i += 1 ))` was 6) and
wrapped a number too large for 64 bits. dash converts the old value as one
number and says `Illegal number` (2) without changing `i`. Fixed by
`arithmOldValue` (`shellquirk/mvdan/expand/arith.go`); the script moved to
`cases/208-arith-assign-old-value.sh`.

`arith-assign-old-value-overflow.sh` (2026-12-17, split out of cases/208
after CI 50181470396 failed row 2.1): the two dashes disagree on a compound
assignment whose old value does not fit in int64. Host dash 0.5.12 says
`Illegal number` (2); alpine's 0.5.13, row 2.1's reference, wraps the value
(0), so no single case can match both. bssh follows 0.5.12.

`arith-readonly-wording.sh` (2026-12-17, HEAD `5a4ea05`, dash 0.5.12) used to
differ: an assignment to a readonly variable inside `$(( ))` was bssh's
`arithmetic expression: i: is read only: " i = 1 "` where dash prints the plain
`i: is read only`. `arithmExpansion` in `shellquirk/mvdan/expand/expand.go`
now passes a `: is read only` error through bare (it still prefixes the others,
but `Illegal number`). The script moved to `cases/210-arith-readonly-wording.sh`
(2026-12-18); `TestScriptArithReadonlyWording` fails without the fix.

`arith-division-before-parse-error.sh` (2026-12-18, HEAD `4be7359`, dash
0.5.12): a division by zero before a later parse error in the same `$(( ))`:
dash parses and evaluates in one descent and reports the division
(`arithmetic expression: division by zero: " 1/0 2 "`), while bssh parses
the whole expression first and reports the parse error (`expecting EOF:
" 1/0 2 "`; `1/0 +` is `expecting primary`). Same for `1 % 0 2` and
`(1/0) 2`. Both exit 2; an error with no later parse error agrees.

`arith-readonly-before-parse-error.sh` (2026-12-18, HEAD `4be7359`, dash
0.5.12): a read-only assignment target with a later parse error in the value:
`readonly i=5; echo $(( i = 1 2 ))` is dash's `i: is read only` and bssh's
`expecting EOF: " i = 1 2 "` (same for `i += x[1]`). The parse error wins in
both for `i = (1 2)`, `i = @`, `i = 1 ? 2` and `i += 1 +`, and a runtime error
in the value is reported by both. Both exit 2.

`expand-error-redirect-order.sh` (2026-12-18, HEAD `328acb5`, dash 0.5.12):
a fatal expansion error on a command with a stderr redirection is written to
the shell's original stderr by dash and through the statement's redirection
by bssh (`echo $(( 1/0 )) 2>/dev/null` prints nothing in bssh; `2>FILE` puts
it in the file). Same for `${x?}` and for export/readonly/local. Both exit 2.
It is the other side of `set-u-redirect.sh` (bssh honors `2>&1`, dash does
not): bssh opens the redirections before expanding the words. Not
`f7681d5`'s regression; the pre-fix binary does the same.

`param-subscript-bad-substitution.sh` (2026-12-18, HEAD `16bc4b7`, dash
0.5.12): `${a[1+1]}` and `${a[b]}` are dash's `Bad substitution` (exit 2)
because dash has no array subscript, while bssh evaluates the index and
exits 0. `${a[1}` is `Bad substitution` in both since `16bc4b7` (bssh said
`reached `}` without matching `[` with `]` at `a93723e`; a subscript that
does not parse is rescanned to the closing brace). `cases/arith-subscript-wording.sh`
already names this as a separate divergence; the script now reproduces it.

`param-subscript-brace-at-eof-bad-substitution.sh` (2026-12-18, HEAD
`86784af`, dash 0.5.12): `echo ${a[$(}` is dash's `Syntax error: "}"
unexpected (expecting ")")` (exit 2), because dash scans the subscript as
ordinary text, while bssh parses it as bash's arithmetic index and rejects
the closed expansion as `Bad substitution` (exit 2). A `$(` opened inside a
subscript is the one inner error dash does not swallow into `Bad
substitution`. Same family as `param-subscript-bad-substitution.sh`.

`param-bad-substitution-nested.sh` (2026-12-18, HEAD `a4fcdf0`, dash
0.5.12): `${x:-${a[1]}}`, `${#x[1]}` and `${!x*}` are dash's `Bad
substitution` (exit 2), while bssh evaluates the subscript inside a default
value (empty line, 0), reads `[1]` as an index on `x` (prints 0) and treats
`${!x*}` as bash's names-by-prefix list (nothing, 0). Same family as
`param-subscript-bad-substitution.sh`; `${!x}` and `${x@Q}` stay in
`param-bad-substitution.sh`.

`param-indirect-expansion.sh` (2026-12-18, HEAD `da5b0e9`, dash 0.5.12):
`${!a}` with `a` set is bash's indirect expansion in bssh (prints the value
of the variable `a` names: `a=x` gives nothing, `a=b; b=y` gives `y`), while
dash has no `!` operator there and says `Bad substitution` (exit 2). Same
for `${!1}` with positional parameters set (bssh prints nothing, not `$1`)
and `${!@}` (bssh prints nothing, 0). `${!x}` with `x` unset already agrees
(`Bad substitution` in both, `520d39b`); a `!` bssh can act on is what
remains. Each line runs in a subshell, since the error is fatal.

`param-unclosed-line.sh` (2026-12-18, HEAD `23e65ca`, dash 0.5.12): an
unclosed `${` at end of input says `Syntax error: Missing '}'` (exit 2) in
both, but the line differs when the expansion holds an operator: dash names
`k+1` for `echo ${#a` plus `k` newlines (`2` for one, `3` for two), bssh
names `max(k, 1)` in every case. A plain `echo ${a` agrees (dash also names
`max(k, 1)`), so the rule depends on what the scanner had read before the
newline: `${a\n:-x\n` is `2` in dash. Only the line differs, never the
wording or the status.

`param-bash-case-fix.sh` (2026-12-18, HEAD `90c88ca`, dash 0.5.12):
`${v^}`, `${v^^}`, `${v,}`, `${v,,}`, `${v/[}`, `${v//}`, `${v:1[}` and
`${v:%%}` are all dash's `Bad substitution` (exit 2), while bssh converts
case (`XYz`, `XYZ`, `xYz`, `xyz`), returns the value unchanged for the fix
forms, and words the bad index as ``[`` must follow a name like a[i] or
``%`` must follow an expression. `${v/[}` is the no-replacement side of
`param-bad-substitution.sh`'s `${x/foo}` and `param-bash-substring-replace.sh`.
`redirect-open-enotdir-eloop.sh` (2026-12-20, HEAD `094012d`, dash 0.5.12):
a redirect open whose path fails with ENOTDIR (a component is a file) or
ELOOP (a symlink loop) kept Go's errno text in bssh: `cannot create
d/file/x: not a directory`, `cannot open d/file/x: not a directory`,
`cannot create loop: too many levels of symbolic links`. dash says
`Directory nonexistent` (output), `No such file` (input) and `Too many
levels of symbolic links`. Both exit 2. `dashOpenError`
(`shellquirk/mvdan/interp/runner.go`) mapped ErrNotExist/ErrExist/
ErrPermission/EISDIR only. Found from the owner's usage-log class
`d57c7ece` (`> /tmp/bssh-test/loglist.txt`, where /tmp/bssh-test is a
binary): there the path was wrong, but the wording differed.

Fixed 2026-12-20 (breaker): ENOTDIR is worded as not-existing, as dash
does, every other errno keeps the C library's text capitalized
(ENAMETOOLONG `File name too long`, ELOOP `Too many levels of symbolic
links`) instead of Go's lower-case one (`strerrorText`, `os_unix.go`), and
the path is printed as typed, not made absolute (`Runner.open` keeps the
typed path in the message). `cases/redirect-open-reason-words.sh` and
`cases/redirect-open-relative-path.sh` pin it, with
`TestRedirectOpenErrorNamesPathAsTyped`; the script moved to `cases/` as
`redirect-open-relative-path.sh`.


The reference matters: bssh aims at plain `sh` (design rule 5), and the
reference shells disagree with each other, so say which dash when comparing.
The list below was measured 2026-12-11 with bssh `bb08e0c` and re-checked
2026-12-12 with `2a210f1`, running each script under bssh, dash and alpine's
busybox ash (ash 1.38, container): it names scripts that were here then, so
read it against the files that are still here. The two dashes disagree:
`ansi-quote.sh` matches dash 0.5.13.5 but not the host's 0.5.12, so say which
dash when comparing:
- match dash (both versions) and ash: `break-count.sh`, `kill-job-status.sh`,
  `wait-job-status.sh` (`bash --posix` is the odd one for the last two, and for
  `break-count.sh`);
- match dash 0.5.13.5 and ash: `ansi-quote.sh`;
- match dash 0.5.13.5 only: `ulimit-args.sh`;
- match ash but not dash: `dot-exec-fallback.sh`,
  `echo-flags.sh`, `param-substring.sh`;
- match dash 0.5.13.5 but not ash: `builtin-error-prefix-context.sh`,
  `kill-args-status.sh`, `kill-finished-job-status.sh`, `kill-option-status.sh`,
  `set-bad-option-name.sh`, `shift-out-of-range.sh`;
- match dash 0.5.12 but not ash: `exit-blanks-ash.sh`;
- added 2026-12-14, each matching one reference: `test-nt-missing.sh` and
  `test-t-bad-number.sh` match `bash --posix` (dash and ash differ);
  `wait-again-status.sh` matches ash (dash and `bash --posix` drop the job);
  `jobs-specs.sh` differs from all three (it takes bash's argument forms, with
  its own wording and status);
- every other script differs from both (`brace-expansion.sh`,
  `builtin-option-wording.sh`, `chld-subshell.sh`,
  `dollar-bracket.sh`, `fatal-status.sh`,
  `interleaved-stdout-stderr.sh`,
  `kill-finished-job-message.sh`, `kill-jobspec-setu.sh`, `printf-errors.sh`,
  `time-keyword.sh`, `trap-chld-status.sh`).

Added to this directory since the lists above (measure them yourself: the
lists are dated snapshots). Measured 2026-12-16 at HEAD `657c659` with the
installed bssh, on a one-machine network (`alpha.net`), against dash 0.5.12 and
`bash --posix`, comparing stdout and exit status:
- `getopts-joined-group.sh` moved back here (with its `.no-sanity`) after the
  getopts OPTIND scan rework (`f977e62`): it matches dash 0.5.12 line for
  line, but 0.5.13.5 (alpine's, row 2.1's reference in CI) reads the rest of
  a joined group after an in-group `OPTIND=2` (`10 o=b`, `11 o=c`) where
  0.5.12 restarts the word (`10 o=a`, `11 o=?`), and bssh follows 0.5.12.
- `jobs-after-wait-list.sh` matches dash in a sample run, but the `wait %2;
  jobs` race the header describes is why it stays here; `bash --posix` lists
  its own format.
- `bash-only-syntax.sh` and `local-dash-export-p.sh` still differ from dash
  (header details hold).
  `param-len-at.sh` and `param-count-length.sh` are fixed: `${#@}` and
  `${#*}` now count the runes of the positional parameters joined by IFS,
  like dash, covered by `cases/200-param-len-list.sh` (2026-12-16).
- `command-fg-jobs.sh` is fixed: `command -p` and `fg` with no job now match
  dash, covered by `cases/190-fg-bg-no-job-control.sh` (`fg`/`bg` wording
  and status 2 without job control).
- `arith-untaken-branch.sh` (2026-12-16, breaker): an arithmetic parse error
  is reported while parsing in bssh but only when dash runs the word, so a
  `$((1 +))` inside a body that never runs (`if false`, `while false`, an
  unmatched `case`, an empty `for`, a function that is never called) stops
  bssh at once, and dash never expands it. The same line also loses the
  statements before the error: `echo one; echo $((1 +))` prints `one` in
  dash and nothing in bssh. Both exit 2; the family is
  `arith-parse-error-subshell.sh`'s (bssh parses the whole script, dash one
  command unit at a time).
  Re-measured 2026-12-17 (builder, dash 0.5.12, one-machine network): the
  line's complete statements before the error are lost too (`echo before;
  echo $((1+)); echo after` prints `before` in dash, nothing in bssh), and
  the child contexts extend past `( )` to a pipeline element, a background
  job, a command substitution and a brace group used as one: dash prints the
  error, continues, and gives `pipe st=0`, `bg st=0`, `assign st=2 x=[]`,
  `brace-pipe st=0`, while bssh stops at the first. Top level and an `if`
  condition are fatal in both. A genuine syntax error (`fi`, an unclosed
  quote or `if`) also loses the line's earlier statements in dash, so only
  arithmetic errors continue. Cause in bssh: `errPass` sets the parser to
  EOF on the first error and `InteractiveSeq` yields the line only after
  parsing it; `syntax.RecoverErrors(1)` was probed and does not recover
  these.

  Re-measured 2026-12-18 at `fb7e54e` (dash 0.5.12, one-machine network):
  the line's earlier statements are fixed (`echo before; echo $((1+)); echo
  after` prints `before` in bssh as in dash:
  `TestScriptArithErrorKeepsEarlierStmts` fails without the parser change).
  The subshell forms above still differ: a static arith error inside `( )`,
  a pipeline element or a command substitution still ends the whole script.
  Untaken bodies: measured below.

  Re-measured 2026-12-18 (breaker, `dc41d0e`, dash 0.5.12, one-machine `home`
  network, HEAD build): the untaken-body half is unfixed for a function
  definition, and it is the arith error that is eager, not the statement.
  `f() { echo in; echo $((1+)); }` alone in a script is exit 0 in dash and
  the error, exit 2, in bssh; `echo top` after it prints in dash and not in
  bssh. A runtime error in the same body (`1/0`, `$((x))`) runs nothing in
  either. When the function is called, both print the error and exit 2, but
  dash prints `in` first and bssh does not: a static arith error in a
  function body still loses the body's earlier statements. The installed
  binary from before `fb7e54e` behaves the same, so this is not a
  regression of that commit.
- `alias.sh` stayed here (renamed `alias-listing.sh`, 2026-12-16): it briefly
  became `cases/202-alias-listing.sh` and made CI red on 33a869a, because a
  bare `alias` listing is `ll='ls -l'` in bssh and dash 0.5.12 and
  `'ll=ls -l'` in alpine's 0.5.13.5 (row 2.1's reference). The `unalias`
  status matches both dashes; the listing cannot match both.
- `kill-job-finished-status.sh` and `getopts-status.sh` moved to
  `cases/203-kill-job-finished-status.sh` and
  `cases/204-getopts-joined-optind.sh` (2026-12-16): on a one-machine network
  bssh matches dash 0.5.12 on stdout and exit status (the `%1` kill status,
  the joined group's OPTIND=2, the unknown option's status 0). Both carry
  `.no-sanity` because `bash --posix` disagrees with dash there. getopts's
  remaining 0.5.12-vs-0.5.13.5 split is `getopts-joined-group.sh`.

Re-measured 2026-12-13 at `7332bcc`: `if-keyword-position.sh` differs from
dash only in stderr -- dash says `Syntax error: "then" unexpected` on
`x=1 if true; then ...`, bssh prints `"if": no command` first and then the
same syntax error with its file:line prefix; stdout and status (2) agree.
It moved to `cases/172-if-keyword-position.sh`; the reserved-word handling
after a `;` still needs the fix.
Re-measured 2026-12-14 at `ea94b74` (dash 0.5.12, bash --posix 5.2 on this
host), each script in its own directory under bssh on a one-machine network,
dash and `bash --posix`, comparing stdout and exit status: 26 scripts matched
dash and are now in `cases/`, moved at HEAD `eeb9f05` after a second
measurement (dash and bssh on a one-machine network, plus `run.sh --bssh`
passing them). 23 needed a `.no-sanity` marker because `bash --posix` 5.2
disagrees with dash on them; `fd-dup-to-std.sh`, `unclosed-wording.sh` and
`write-errors-lost.sh` pass the sanity run too (for the last two the stderr
wording the notes record may still differ). Two names in the old list were
stale: `arith-cond-true-arm.sh` had already moved to
`cases/186-arith-untaken-arm.sh` (two `?:` wordings still differ, see its
note), and `kill-finished-job-status.sh` is gone from the repository (no
commit in this history ever held it). `exit-multiple-args.sh` still matches
dash but stays here: `bash --posix` refuses it, and the status after that is
1 in bash 5.2 and 2 in bash 5.3 (the CI runner), so the sanity run would
depend on the host's bash.
Corrected 2026-12-14: `arith-binary.sh`, `set-o-listing.sh` and
`ulimit-args.sh` moved back here from `cases/`. Row 2.1 in CI runs in
`alpine:latest`, whose dash is 0.5.13.5, and it failed on all three: that dash
rejects `0b101`, lists `pipefail` where 0.5.12 lists `privileged`, and is killed
by SIGXFSZ (exit 153) on `ulimit -f 99999999999999999999`. They are reference
disagreements between the two dashes, not bssh bugs; each header now says so.

Re-measured 2026-12-12 at HEAD (after `2f0f2a0`) on the host and in an
alpine container (`alpine:3`: dash 0.5.13.5, busybox ash 1.38, bash 5.3),
comparing stdout and exit status of each script under bssh, dash, busybox
ash and `bash --posix`. This is a dated snapshot, not the current list: some
of the scripts it names have since moved to `cases/`. The dated notes below
keep each script's own details.
- match dash and ash (bash --posix, run.sh's default reference, differs):
  `break-count.sh`, `builtin-option-wording.sh`,
  `builtin-p-options.sh`, `fatal-status.sh`, `kill-job-status.sh`,
  `wait-job-status.sh`;
- match dash only (ash differs): `builtin-error-prefix-context.sh`,
  `kill-args-status.sh`, `kill-job-finished-status.sh`,
  `kill-option-status.sh`, `shift-out-of-range.sh`;
- match ash only (dash differs): `dot-exec-fallback.sh`,
  `kill-jobspec-setu.sh`, `source-failure-status.sh`,
  `echo-flags.sh`, `param-substring.sh`,
  `read-r-backslash.sh`, `trap-err.sh`;
- match bash --posix only: `assign-append.sh`, `bash-syntax.sh`,
  `brace-expansion.sh`, `builtin-word.sh`, `dollar-bracket.sh`,
  `getopts-status.sh`, `time-keyword.sh`,
  `trap-during-read.sh`, `local-naked-value.sh`, `kill-live-job-status.sh`,
  `lineno-random.sh`, `ansi-quote.sh`, `printf-b-hex.sh`, `exit-blanks-ash.sh`,
  `set-bad-option-name.sh`, `interleaved-stdout-stderr.sh`;

- match none of the three: every other script: `alias.sh`,
  `chld-subshell-fire.sh`, `chld-subshell.sh`, `closed-fd-writes.sh`,
  `dev-std-uses-saved-fd.sh`,
  `export-p-format.sh`, `fd-dup-to-std.sh`,
  `getopts-function-optind.sh`,
  `kill-finished-job-message.sh`, `local-dash.sh`,
  `param-bad-substitution.sh`,
  `set-u-redirect.sh`,
  `trap-chld-status.sh`, `trap-err-nested-fire.sh`, `trap-wait-status.sh`,
  `ulimit-args.sh`, `ulimit-subshell.sh`,
  `write-errors-lost.sh`.
Four added while this was measured (`8ed1533`, `1b60596`) were run after:
`export-array-name.sh` and `for-readonly-var.sh` match none of the three.
`exit-multiple-args.sh` stays here: on 2026-12-13 at `7332bcc` bssh and dash
print `a` and exit 1, but bash --posix exits 1 in bash 5.2 and 2 in bash 5.3
(the CI runner, Ubuntu 24.04): it refuses `exit 1 2` with `too many arguments`
and the status after that changed between versions. It was `cases/166` for a
day (a630e9e) and made CI red on every push after it; `de98afd`'s run 49122345903
failed only on it.

Another, measured 2026-12-12 at `bd3282c`: `declare-builtin.sh` -- dash and
ash have no `declare`/`typeset` (`not found`, 127, script carries on); bssh
implements them, and `declare -Z` is `invalid option "-Z"` with status 2
(commit after bd3282c) where bash --posix says `-Z: invalid option` plus a usage line.

A later one, measured 2026-12-12 on `5d4f82d`: `local-naked-value.sh` differs
from dash (which keeps the outer value for a naked `local x`) and matches
`bash --posix`. It is not in the lists above, which predate it.

Another, measured 2026-12-12 on `bd11da5`: `export-p-format.sh` differs from
dash 0.5.12 (`export -p`/`readonly -p` print `declare -x` lines in bssh).

Also on `bd11da5`: `set-listing.sh` -- a bare `set` lists every variable in
dash and nothing in bssh. Fixed 2026-12-13: a bare `set` now prints dash's
`NAME='value'` lines (sorted, `'` as `'"'"'`, nothing for `set -`), so the
script is `cases/153-set-listing.sh`.

Re-measured 2026-12-13 at HEAD `39c5ff3` (dash 0.5.12): the option set is
dash's now. bssh accepts every `set` option dash does, `-b/-m/-p/-v` and the
`-o` names `monitor`, `vi`, `emacs`, `notify`, `privileged`, `nolog`, `stdin`,
`ignoreeof`, `interactive` and `debug` (`ae7e6e5`), `set -v` echoes the lines it
reads (`421ad8a`), and `-h`, `-t`, `-Z` are `Illegal option` in both. `set -o`/`set +o`
now list in dash's shape (header, padded columns, dash's order), so
`set-o-listing.sh` matches dash 0.5.12 byte for byte; it stays here only
because the references disagree on the listing itself (bash --posix's set and
format, and alpine dash 0.5.13's pipefail instead of privileged). It was
`cases/set-o-listing.sh` for a while and moved back on 2026-12-14 (see the
corrected note above): row 2.1 in CI runs alpine's dash. The
portable part is `cases/152-set-o-state.sh`.
`set -o pipefail` is dash's `Illegal option` too now (`445b96f`), and a bare `set`
lists as dash does (`cases/153-set-listing.sh`).
`set-options.sh` keeps only `shopt` (bssh's own bash-style list, `not found` in dash).
And on `29aa991`: `closed-fd-writes.sh` -- a write to a closed descriptor
fails in dash (`echo: I/O error`, `Bad file descriptor`, status 1 or 2) and
succeeds silently in bssh (status 0); a closed extra descriptor is
`unhandled >& arg: "3"` (status 1) in bssh, `3: Bad file descriptor`
(status 2) in dash. Re-measured 2026-12-14 at `73e81ff` (dash 0.5.12,
one-machine `alpha.net`): `st=2` (the closed extra descriptor) and `after`
match dash, and so does the script's exit status; the writes to a closed
std descriptor still succeed silently in bssh (`echo-closed=0
printf-closed=0 cat-closed=0`, dash 1) -- only the extra descriptor was
fixed, by `bf0948d`. On stderr bssh prints the extra descriptor's message
once and dash prefixes each builtin message with the builtin's name again
(`echo: echo: I/O error`), and bssh prints nothing for the three closed std
descriptors. The script's own header still shows the old `0` values and is
right about them.
And on `22135a0`: `write-errors-lost.sh` -- a builtin's write that fails
after the open succeeded (`> /dev/full`, also on a descriptor above 2) is
`I/O error` with status 1 in dash, and silently succeeds (status 0) in bssh.
Fixed 2026-12-14 (`d8db34c`): the status and stdout match dash now
(`printf-full=1 echo-full=1 exec3-full=1 group-full=1 cmdsub-full=1`); the
remaining difference is stderr wording, the builtin's name once in bssh and
twice in dash, as in `closed-fd-writes.sh`. `cases/179-builtin-write-error.sh`
covers the status and stdout.
Fixed 2026-12-13: `while-status.sh` -- a `while`/`until` loop's status is
the last body command in dash (1 for `do false; done`), and bssh cleared it
each iteration and reported 0. It is now `cases/155-loop-status.sh`.
And on `8bacb08`: `getopts-status.sh` -- dash leaves OPTIND at 2
inside a joined `-ab` group and returns 0 (o=?) for an unknown option,
bssh reports OPTIND=1 then 2 and returns 1 at once. `cd-path.sh` -- dash
searches CDPATH and, with HOME unset, still changes directory; bssh
ignored CDPATH and failed with `empty directory path` -- is fixed
2026-12-14 (bssh now searches CDPATH and echoes the hit as dash does, and
`cd -` without OLDPWD stays put), and it is `cases/180-cd-path.sh`.
And on `2690b45`: `sigpipe-kills-shell.sh` -- fixed at `aa1d240`: a builtin
writing into a pipe whose reader exited no longer kills the shell. It is now
`cases/144-sigpipe-keeps-shell.sh` (dash, ash and bash --posix all finish the
loop).
And on `d944bc8`: `trap-pipe-on-broken-pipe.sh` -- fixed (the shell's PIPE
trap no longer fires for a kernel-delivered SIGPIPE; a delivered SIGPIPE is
dropped in PendingSignals while an explicit `kill -PIPE $$` still ends the
shell with 141 untrapped and runs its trap trapped, as in dash). It is now
`cases/145-trap-pipe-on-broken-pipe.sh`, and aa1d240's swallowed explicit
`kill -PIPE $$` is pinned by `TestKillPipeSelf` in internal/session.
And on `6310d64`: `read-r-backslash.sh` -- `read -r` keeps a backslash in
bssh and bash, dash 0.5.12 removes it (a dash bug, fixed in newer dash);
the corpus reference is dash, so this is a reference divergence, not a
bssh bug. Fixed 2026-12-13: `exec-noexec-status.sh` -- `exec` of an existing
file that is not executable was `no command` with 127 in bssh; it is 126
`Permission denied` now, as in dash and bash (`TestPermissionDeniedIs126`). It
is now `cases/160-exec-noexec-status.sh`, and a plain command word (a
directory, a non-executable file) is `cases/159-exec-permission.sh`.
Fixed 2026-12-14 at `1eac5c1`: `noclobber-status.sh` -- the refusal message is
dash's `cannot create FILE: File exists` now (it was `open FILE: file already
exists`), so it is `cases/178-noclobber-status.sh`.
`lineno-random.sh` -- LINENO and RANDOM are set in
bssh and empty in dash. `bash-syntax.sh` -- arrays, `[[ ]]` and `${a[1]}` run in
bssh and are syntax errors in dash; re-measured 2026-12-14 at `f2e32fe`, `((x++))`
is now an error in bssh too (`+` must be followed by an expression).
And on `9453af9`: `hash-listing.sh` -- a bare `hash` prints the remembered
command paths in dash once a command was looked up or run, and nothing in bssh.
Also on `9453af9`: `param-bad-substitution.sh` -- `${x@Q}` and `${x/foo}` are
`Bad substitution` (exit 2) in dash and expand in bssh (nothing, 0, when `x`
is unset). `${%x}` is `Bad substitution` in dash too, but bssh stops in the
parser with `` `${%foo}` is a mksh feature; tried parsing as bash `` (exit 2,
line and column), so only the wording differs. `${!x}` was bssh's `invalid
indirect expansion` (status 1) and is now `Bad
substitution` too (520d39b, 2026-12-18); `${x y}` and `${x!}` already agreed.
And on `21b8598`: `builtin-word.sh` -- `builtin CMD` runs CMD as a builtin
in bssh; dash has no `builtin` word and fails with `builtin: not found`
(127).
And on `21b8598`: `fd-dup-to-std.sh` -- `exec 4>&2` then a write through 4
is `unhandled >& arg: "2"` in bssh (status 1, nothing written); dash writes
to stderr. `cases/98-fd-edges.sh` duplicates 2 onto 4 on its line 6, so it
silently loses the `err-4` line too.
And on `1aa3873`: `dev-std-uses-saved-fd.sh` -- a write to `/dev/stdout` or
`/dev/stderr` goes to the descriptor as it is at open time in dash (and bash),
so it lands in the redirected file; bssh writes to the shell's saved copy
instead, so the terminal gets it and the file gets the shell's echoes.




Compare against the shell you mean, and re-check it, before moving one:
`sh-c-positional-params.sh` matched both references and is now the case
`sh-c-positional-params`.

Run one against a one-machine network:

    tests/corpus/run.sh --only 23-redirect-fd   # after copying it into cases/

or directly, comparing `sh FILE` with `bssh net FILE`.
And on `bf0948d`: `local-dash.sh` -- `local -` saves the shell options in
dash and bash and restores them at return; bssh fails with `local: -: bad
variable name` (status 2). `set-o vi`, `emacs` and `nolog` are accepted now
(cases/149-set-dash-options.sh). `kill-live-job-status.sh` -- `kill %1` on a live job
returns 1 in dash (and does not kill it) and 0 in bssh (and kills it);
bash --posix sides with bssh. Found by breaker.
Measured 2026-12-12 on `bf0948d`: `trap-err-nested-fire.sh` -- an ERR trap fires once per failed command in bash; bssh fires it again for every enclosing statement (3 times for one `false` in a function, 6 for two calls). dash has no ERR trap, so the reference is `bash --posix`.
Measured 2026-12-12 on `ff5c519`, re-measured on `938f90e`:
`arith-error-wording.sh` -- both shells exit 2 on a bad arithmetic literal;
dash says `arithmetic expression: expecting EOF: "08"` (or `Illegal number:
08` for a variable's value) and bssh says the same. For `$((1 +))` bssh printed
a bare parser error (`bssh:1:11: ...`) with no `arithmetic expression:`
prefix; fixed since (it now says dash's `expecting primary: "1 +"`), and the
file is the case `139-arith-error-wording.sh`. Found by breaker.
Measured 2026-12-12 on `4e53cc9`: `wait-terminated-message.sh` -- after
`kill $p; wait $p`, dash and busybox ash print the job message `Terminated`
on stderr (status 143 both); bssh prints nothing. bash --posix prints nothing
either, so the bash reference sides with bssh; the aim is sh. Found by
breaker. It is now `cases/168-wait-terminated-message.sh`: on 2026-12-13 at
`7332bcc` the status and stdout agree with both references, and the corpus
compares only those; the missing `Terminated` line stays a documented gap.
Measured 2026-12-12 on `4e53cc9`: `chld-subshell-fire.sh` -- a CHLD trap
fires in dash and busybox ash when any subshell ends, builtins-only included
(`(true)`, `(sleep ...)`, `x=$(true)`, a pipeline). bash --posix fires it for
all of those too (twice for a two-process pipeline). bssh fires it only for a
real external child reaped through its job table (`sh -c true`, a background
job). cases/132 covers a foreground child's status, not this. Found by
breaker.
Fixed 2026-12-13: `getopts-dashdash.sh` -- after a `--`, dash, busybox ash
and bash --posix all leave OPTIND past it (`shift $((OPTIND-1))` leaves
`-b`); bssh left OPTIND on the `--`, so `rest` was `-- -b`. It is now
`cases/157-getopts-dashdash.sh`. Found by breaker.
Fixed 2026-12-14: `export-f-functions.sh` -- bssh accepted `export -f` (a
bash extension) and printed the function, status 0, where dash and busybox
ash say `Illegal option -f`, status 2. It is now the same error in bssh, and
the script is `cases/183-export-f-functions.sh`. Found by breaker.
Measured 2026-12-12 on `4e53cc9`: `alias.sh` -- dash and busybox ash print
`ll='ls -l'`; bssh prints `alias ll='ls -l'`, and `alias NAME` for a missing
name is `alias: NAME not found`, status 1, as dash (the message carries bssh's
`FILE: LINE:` prefix and quotes the name). In a script dash defines aliases
but never expands them; bssh expands them (also inside functions). bash
--posix measured too: it lists like dash. Found by breaker.
Fixed 2026-12-15: `unalias` -- bssh was silent, status 0, for a missing name;
it is now `unalias: NAME not found`, status 1, with dash's option parsing and
`-a` (`a5b8ef7`, `cases/188-unalias.sh`).
Fixed 2026-12-16: `exit-trap-return.sh` -- a `return` or `exit` in a trap body
now ends the body, and the status is handled as the trap's: in an EXIT trap a
`return` keeps the script's status (dash 0 after `echo body`, 1 after `false`)
and `exit` wins; in a signal trap both end the shell with their status
(`cases/205-trap-return.sh`, `206-trap-exit-body.sh`, `207-signal-trap-return.sh`).
Measured 2026-12-12 on `4e53cc9`: dash and busybox ash exit 0, bssh exited 5
(the trap's return became the shell status); bash --posix exits 2 (it refuses
the return). Found by breaker.
Fixed 2026-12-13: `wait-nonchild-message.sh` -- `wait PID` for a non-child
process: dash and busybox ash are silent (127); bssh printed the bash message
`wait: pid N is not a child of this shell` (127). It is now
`cases/156-wait-nonchild.sh`. Found by breaker.
Measured 2026-12-12 on `4e53cc9`: `xtrace-format.sh` -- `set -x` lines.
dash prints `+ echo a b c` (words unquoted), no trace for `for`/`case`
headers, and traces `export V=1`; bssh prints `+ echo 'a b' c` (quoting
kept), traces the `for` header each iteration and the `case` line, and does
not trace `export`. busybox ash and bash --posix measured too: ash quotes
like bssh but traces neither header; bash traces both headers and
`export`. Found by breaker. It is now `cases/169-xtrace-format.sh` (stdout
and status agree with bash --posix; the trace text is stderr, which the
corpus does not compare).
Measured 2026-12-12 on `4e53cc9`: `arith-shift-overflow.sh` -- a shift count
of 64 or more gives 1, 2, -1, 8 (the count masked to 6 bits) in dash, busybox
ash and bash --posix; bssh gives 0 for all four. Found by breaker. Fixed
2026-12-14 (the count is masked as dash's C intmax_t does) and moved to
`cases/187-arith-shift-count.sh`.
Measured 2026-12-12 on `4e53cc9`: `source-failure-status.sh` -- `source` (the
bash spelling) of a missing file: dash has no such word (`source: not found`,
127, script continues); bssh prints `source: cannot open ...` and stops with
1, like busybox ash and bash --posix. Found by breaker.
Measured 2026-12-12 on `8837302`: `export-array-name.sh` -- `export a[1]=2`
and `readonly b[1]=2` are accepted (0) by bssh, making variables named
`a[1]`/`b[1]`; dash and busybox ash reject them (`bad variable name`, 2) and
bash --posix too (`not a valid identifier`, 1). `unset "x[1]"` on a plain
`x` is `x: not an array variable` (1) in bssh and bash, `bad variable name`
(2) in dash and ash. `exit-multiple-args.sh` -- `exit 1 2`: dash and ash
exit 1 silently; bssh once printed `exit cannot take multiple arguments`
(bash --posix prints `exit: too many arguments`) -- fixed; it stays here
because bash --posix's status differs by version (see above).
`arith-literal-wording.sh` --
`$((08))`: bssh now says dash's `expecting EOF` too (re-measured on
`938f90e`); ash says `arithmetic syntax error`. Its `$((1 +))` line is fixed
too, and the file is now the case `140-arith-literal-wording.sh`.
Found by breaker.
Measured 2026-12-12 on `8837302`: `for-readonly-var.sh` -- a readonly `for`
variable ends the script in dash and ash (2) and bash --posix (1); bssh
prints the same message but skips the body, runs on and exits 0. Found by
breaker.
Measured 2026-12-12 at HEAD `045c85d` (dash 0.5.12), resolved 2026-12-14: `arith-dash-rejects.sh`
-- `$((1,2))`, `$((a[1]))`, `$((a[0]=1))`, `$((x++))`, `$((2**3))` and the prefix `++x` now
match dash (bssh rejected the subscripts, the doubled signs and `**`, and the file was re-measured).
`arith-parse-error-subshell.sh` -- a parse error in `$(( ))`
inside a subshell is fatal in bssh (the rest of the script does not run) and
not in dash (`st=2 after`); a runtime error, `1/0`, is not fatal in either.
Found by breaker.
Measured 2026-12-12 at HEAD `1b60596`: `dot-stdin.sh` -- `. /dev/stdin` with
a here-document on stdin runs the text in dash, busybox ash and bash --posix
(`sourced`, then `return 5` gives after=5); bssh runs nothing and prints
after=0. With a pipe bssh reads nothing either. Found by breaker.
Measured 2026-12-12 at HEAD `13c28d6`: `arith-nonnumeric-var.sh` and
`arith-binary.sh`, moved out of cases/ because the references disagree.
`x=abc; echo $((x))` is `Illegal number: abc` and exit 2 in dash; busybox ash
and bash --posix print 0 and carry on. `0b101` is 5 in dash; busybox ash says
`arithmetic syntax error` (2), bash --posix `value too great for base` (1).
bssh follows dash on both. Found by CI: cases 100, 101 and 138 failed the
portable check and row 2.1 in alpine, where sh is ash, not dash.
Measured 2026-12-12 at HEAD `938f90e`: `return-status-truncation.sh` -- a
function's `return 300` is 300 in dash and 44 (8 bits) in bssh, busybox ash
and bash --posix; `return 256` is 256 in dash, 0 in the other three. `exit`
is truncated by every shell. `here-string.sh` -- `cat <<< hi` is a syntax
error (2, nothing runs) in dash and busybox ash, and prints `hi` in bssh and
bash --posix. Found by breaker.
`arith-literal-saturation.sh` -- an integer literal past the int64 range
saturates at the bounds in dash (`9223372036854775808` is MAX) and wraps in
bssh, busybox ash and bash --posix (MIN); also `-9223372036854775808 / -1`.
Found by breaker at HEAD `8bbd752`.
Measured 2026-12-12 at HEAD `045c85d` (dash 0.5.12): `arith-subshell-fatal.sh`
-- a parse error in `$(( ))` inside a subshell ends the whole script in bssh
(exit 2, `out 2` and `more` never run) and only the subshell in dash (the
script carries on and exits 0). A runtime error, `1/0`, is not fatal in
either, and at top level both are fatal. Found by builder; the same
difference is noted in `arith-parse-error-subshell.sh` from breaker.
Re-measured 2026-12-13 at `70f27d8` (dash 0.5.12): `arith-parse-error-subshell.sh`
still diverges, and so does `arith-subshell-fatal.sh`. dash prints the error for
each `$(( ))` unit and carries on (`st=2 after`, and the script exits 0); bssh
exits 2 at the first one (line 17), so the rest never runs. An unclosed `$((
at a line's end no longer panics: `echo $((` is dash's `Syntax error: Missing
'))'`, exit 2, in both, also inside a subshell.
Measured 2026-12-12 at HEAD `f50d0fe`: `arith-error-wording.sh` and
`arith-literal-wording.sh` (cases 139 and 140 until `05449d3` moved them
out) -- the references disagree on the exit status of a fatal arithmetic
error (dash 2, bash --posix 1), which run.sh's portability check compares.
They still record dash's exact wording; run them under dash or bssh to
compare.
Measured 2026-12-13 at HEAD `00f9db1` (dash 0.5.12): `arith-lazy-branch.sh`
-- dash parses the whole arithmetic expression before evaluating it, so a
syntax error in the untaken side of `&&`, `||` or `?:` is still exit 2
(`$(( 0 && @ ))`, `$(( 0 ? @ : 2 ))`, `$(( 1 ? 1 : x[1] ))`); bssh
short-circuits and never parses that side, so it prints a value and exits 0.
A runtime error there (`1/0`) is no error in either. Found by breaker.
Now fixed (`433f223`, 2026-12-14): bssh parses the untaken side too, and the
script moved to `cases/186-arith-untaken-arm.sh`. One `?:` wording gap stays:
`$(( 0 ? @ : 2 ))` is `expecting ':'` in bssh and `expecting primary` in dash.
Measured 2026-12-13 at HEAD `1b9dadd` (dash 0.5.12): `arith-literal-saturation-use.sh`
-- operations on an out-of-range literal, which dash clamps at the int64 bounds
and bssh wraps modulo 2^64: `- -9223372036854775808` is MAX in dash and MIN in
bssh, `9223372036854775808 - 1` is ...806 and ...807, `0x8000000000000000 & 1`
is 1 and 0, `0x8000000000000000 >> 1` is 4611686018427387903 and
-4611686018427387904. The literal itself is the older
`arith-literal-saturation.sh`; this is every later operation on it. Found by
breaker.



Measured 2026-12-12 at HEAD `05449d3` (dash 0.5.12):
`arith-comma-bracket-wording.sh` -- more arithmetic errors where bssh's
wording or result differs from dash. Re-measured 2026-12-14 at HEAD
`3820047`: `$(( x[1] + ))` and `$(( 1 , ))` now say `expecting EOF` in bssh
too, as dash does (`fd6cd4c`). `$(( 1.5 ))` and `$(( f(1) ))` were
`expecting EOF` in dash (it reads `1` then `.5` as junk, `f` then `(1)`) where
bssh said a zsh feature was tried as bash; `1.5` now says `expecting EOF` too,
and inside parentheses `expecting ')'` (`x.5` after a name assigned on the
same line still skips dash's name conversion -- a separate gap). `$(( (1 , 2) ))` and `$(( (1 + ) ))`
now agree with dash: `expecting ')'` and `expecting primary`.

Measured 2026-12-12 at HEAD `f2f91c5` (dash 0.5.12), the same gap inside
parentheses. Re-measured 2026-12-13 at HEAD `a6b1b3d`: `(a[ )` and `(1 = )`
now word every error inside an open `(` as dash does, `expecting ')': " ... "`.
Re-measured 2026-12-14 at HEAD `15e62ee`: `(x[1] + )` gets dash's
`expecting ')'` too, and a bad token after a comma (`1 , @`, `(1 , @)`) now
says `expecting EOF` / `expecting ')'` as dash does. `(1 , 2)` and
`(1 , + 2)` are `expecting ')'` in both now: a comma stops the expression.
Found by breaker.

`$(( (08) ))` matches dash (and bssh) but is not
portable against `bash --posix`, which is run.sh's second side when dash is
the reference (`(08: value too great for base`, status 1): it is
`164-arith-paren-octal.sh` here, and `tests/corpus/one-machine/run.sh
--only 164-arith-paren-octal` passes. Found by breaker, moved back by
builder after CI failed on the portable check.

Measured 2026-12-13 at HEAD `73f63ee` (dash 0.5.12), re-measured 2026-12-14
at HEAD `1e4deef`: the comma gap inside a subshell.
`( echo $(( 1 , 2 )) )`, `( echo $(( (1 , 2) )) )` and
`( echo $(( x = 3, x + 1 )) )` are parse errors in dash (the subshell exits
2, nothing printed) and bssh now says the same words with the same status.
bash --posix has a comma operator, so the sanity side is skipped and it is
`cases/185-arith-comma-subshell.sh`. Found by breaker.

Measured 2026-12-12 at HEAD `8ed52d8` (dash 0.5.12, bash --posix, ash
1.38 in an alpine:3 container): `trap-kill-stop.sh` -- SIGSTOP cannot be
caught. dash, bash --posix and ash accept `trap CMD STOP` (status 0, and
`trap` lists it) but still stop on `kill -STOP $$`, needing an outside
SIGCONT; bssh runs the trap, and `trap '' STOP`, and reaches the end with 0.
The SIGKILL half is fixed: `kill -9 $$` now ends bssh with 137 as in the
references (`cases/146-trap-kill-uncatchable.sh`). Found by breaker.

Measured 2026-12-12 at HEAD `c76311e` (dash 0.5.12):
`subshell-paren-syntax.sh` -- `echo ( a )` is a parse error in both (exit 2,
nothing runs), with different wording: dash says `Syntax error: word
unexpected (expecting ")")`, bssh said `` `foo(` must be followed by `)` ``
at column 1 whatever the command was. A "(" after a command name is a word
in dash, not a subshell. Found by breaker. It moved to
`cases/170-subshell-paren-syntax.sh` on 2026-12-13 (`7332bcc`): stdout and
status (2) agree and the corpus compares only those. Fixed 2026-12-13:
bssh now says `Syntax error: word unexpected (expecting ")")` at the word,
as dash does (test: `TestArithmParseErrorMatchesDash`).

Measured 2026-12-13 at HEAD `0984696` (dash 0.5.12, bash --posix, ash 1.38
from the host's busybox): `exec-success-exit-trap.sh` -- a successful `exec`
replaces the shell, so the EXIT trap does not run: `trap 'echo bye' EXIT` then
`exec /bin/true` prints nothing in dash, ash and bash --posix, and `bye` in
bssh. It is the same for an exec'd script or a child that exits non-zero
(`exec /bin/sh -c 'exit 3'`: nothing in dash, `bye` in bssh), and the lines
after the exec do not run in either. An exec that fails, or one with only
redirections, is an ordinary command: the trap runs in both. Found by builder.

Measured 2026-12-13 at HEAD `da53235` (dash 0.5.12): `exec > FILE` with no
command, followed by more lines. In dash the redirection stays in effect for
the rest of the script and the EXIT trap runs with the script's normal
output: `trap 'echo bye' EXIT`, `exec > out`, `echo in` writes `in` to `out`
and prints `bye` on the terminal. In bssh the EXIT trap also runs but its
output goes to the redirected file: `out` holds `in` and `bye`, and nothing
is printed. Not yet a corpus case (no script for it).

Fixed 2026-12-13: `job-number-reuse.sh` -- after `wait %1` collected a job,
dash forgot it and gave the next background job %1 again (`wait %1` then
returned the new job's 4); bssh kept the waited job listed and numbered the
new one %2, so `wait %1` returned the old 3. It is now
`cases/161-job-number-reuse.sh`.
Fixed 2026-12-13: `dollar-bang.sh` -- `$!` of a background command that
starts one external program is its real pid now, as in dash, not the job id
`g1`: bssh's exec handler is a middleware, and the shell only asked the
default handler for the pid. It is now `cases/162-dollar-bang.sh`; a
background builtin or subshell still has no pid of its own and keeps `g1`.
Fixed 2026-12-13: `hash-listing.sh` -- the shell keeps a command table now,
as dash does: a bare `hash` lists the remembered paths sorted by name,
`hash -r` clears it, `hash NAME` remembers one, and `type`/`command -V` say
`NAME is a tracked alias for PATH` once a name is in it. It is now
`cases/163-hash-listing.sh`.

Measured 2026-12-13 at HEAD `5a8e98c` (dash 0.5.12):
`arith-paren-primary.sh` -- a token that starts no primary inside
parentheses: dash's grammar has not read a value, so it wants a primary,
`expecting primary: " ( @ ) "`; bssh now says `expecting ')': " ( @ ) "`.
Same for `:`, and with more after the token (`( @ 1 )`, `(@ 1)`). bssh
matched dash on `( @ )` and `( : )` before the `expecting ')'` change
(commit 5a8e98c); `(@ 1)` was already `expecting ')'` in bssh. Outside
parentheses both still say `expecting primary`. The `expecting ')'`
wording is right only once a value was read (`(08)`, `( 0x )`, `(x@)`).
Found by breaker.

Narrowed 2026-12-13 at HEAD `269be26`: `(@ 1)` and `( @ 1 )` now say
`expecting primary` as dash does. An extra `)` after a value (`(1))`,
`(1 + 2))`) is `expecting EOF` again, as dash says, while a bracket mismatch
(`(a[1)`) keeps the `')'`. Re-measured 2026-12-13 at HEAD `a6b1b3d`:
`( @ )`, `( : )`, `( : 1)` and `(: 1)` now match dash (all `expecting
primary`), and a bad token after a comma (`(1, @)`, `((1, @))`) now wants
the `)` in bssh too, as dash does.
Re-measured 2026-12-14 at HEAD `f2e32fe`: the four that were open here now
match dash -- `(a ++)`, `(a --)`, `(a[1])` and `(1[2])` are all exit 2 in both
(`expecting primary` for the first two, `expecting ')'` for the subscripts).

Measured 2026-12-14 at HEAD `8deb634` (dash 0.5.12): `jobs-specs.sh` --
`jobs` arguments. dash reads a spec as a `%jobspec` only, so `jobs 1`,
`jobs extra` and `jobs $!` are `No such job: WORD` with status 2; bssh also
matches a bare job number, a command word and a pid (`1: no such job`,
status 1; `[1] + Running`, status 0). With `jobs %2 %1`, dash lists in the
given order and keeps the job table's `+`/`-` marks (`[2] +`, `[1] -`);
bssh lists in table order and marks by line (`[1] +`, `[2] -`). For a
background subshell, which has no pid of its own in bssh, `jobs -p %1` and
`jobs -l %1` print the job id `g1` where dash prints a pid. The bare-number,
word and pid forms are bash/ash behaviour, not sh's. Found by breaker.

Measured 2026-12-14 at HEAD `8deb634` (dash 0.5.12, busybox ash 1.38, bash
--posix): `test-nt-missing.sh` -- `[ FILE1 -nt FILE2 ]` with a missing
second operand. POSIX says -nt is true when FILE1 exists and FILE2 does
not, and bssh and bash --posix follow that (`[ here -nt absent ]` is 0);
dash and ash only compare mtimes, so both operands must exist and both
give 1 (same mirror for `-ot`). bssh aims at sh, which here disagrees with
POSIX; recorded, not yet a corpus case. Found by breaker.

Measured 2026-12-14 at HEAD `8deb634` (dash 0.5.12, busybox ash 1.38, bash
--posix): `test-t-bad-number.sh` -- `[ -t WORD ]` with a non-number WORD is
`[: Illegal number: WORD` with status 2 in dash and ash (ash words it
`WORD: bad number`); bash --posix and bssh answer 1, as if the descriptor
were not a terminal. `[ -t 1 ]`, `[ -t -1 ]`, `[ -t 08 ]` and `[ -t +1 ]`
are 1 everywhere. Found by breaker.

Measured 2026-12-14 at HEAD `97887b1` (dash 0.5.12, bash --posix): `wait-again-status.sh`
-- a second `wait` on a job already collected. dash drops a waited job from the
job table, so `(exit 3) & p=$!; wait $p; sleep 0.1; wait $p` is st=127 (silent)
in dash and bash --posix, and st=3 in bssh; `sleep 0.1 & p=$!; wait $p;
sleep 0.1; wait $p` is 127 there and 0 in bssh. The bssh job keeps its exit
status in `r.bgProcs` and `lookupBgProc` matches it again by id. Found by breaker.

Measured 2026-12-14 at HEAD `d4ec16c` (dash 0.5.12): `unclosed-wording.sh`
-- an unclosed construct at the end of the input. Some still differ:
every unclosed `${` at EOF (dash says `Syntax error: Missing '}'`; bssh says
`not a valid parameter expansion operator: "\n"` for `${a`/`${!a`, `end of
file unexpected (expecting "}")` for `${`/`${a:-`/`${a:1`, `cannot combine
multiple parameter expansion operators` for `${#a`, `` `[` must be followed
by an expression `` for `${a[`), `((1`/`((1)`/`((1+` (dash: `end of file
unexpected (expecting ")")`, bssh: `(expecting "))")`, `reached `)` without
matching `((` with `))`, `` `+` must be followed by an expression ``),
`case a in b|` with a newline (bssh says `newline unexpected`, dash says
`end of file unexpected`), `( }` and `if }` (bssh adds `(expecting ...)`,
dash does not), `for )` (dash `Bad for loop variable`), and `a & b |` (dash
reports the parse error and runs nothing, bssh runs `a` first).
These now match, after `efc76fc`, `5baf61f`, `f3cb1e3`, `2d851cd` and
`d4ec16c`: a lone operator (`;` `&` `;;` `&&` `||` `|` `|&` `;&`), `( ;`,
`{ ;`, `(`, `( `, `( # c`, `a | (`, `! (`, `case a in b) (`, `( a`, `( )`,
`{ a`, `echo $(`, `echo $((1+`, and an unclosed quote at EOF (single and
double quote: `Unterminated quoted string`; backquote: `EOF in backquote
substitution`). The script lists both sets; to see bssh's
line for one, run `bssh net FILE` by hand. Found by breaker.


Measured 2026-12-14 at HEAD `15e62ee` (dash 0.5.12): `arith-cond-true-arm.sh`
-- around a `?:` arm. dash's `cond()` reads the true arm with `assignment()`,
then checks for the colon, then reads the false arm through `cond()` even
when the condition was true; bssh evaluates only the arm it takes. So
`$(( 1 ? 2 : @ ))` is `expecting primary` in dash and prints 2 in bssh;
`$(( x[1] ? @ : 2 ))` (x unset) is `expecting EOF` in dash and prints 2 in
bssh; and `$(( 1 ? 2 , 3 : 4 @ ))` words `expecting ':'` in dash but
`expecting EOF` in bssh. `$(( 1 ? 2 , (3) : 4 ))` and `$(( 1 ? 2 , @ : 4 ))`
now word `expecting ':'` in both (the comma entries were fixed since; see
`fcf66bc`), and `$(( 1 ? @ : 3 ))` is `expecting primary` in dash but
`expecting ':'` in bssh after `4af00b1`, which words a bad token in a true
arm against the `:` check. The script lists them in an order where bssh's own
fatal errors come last. Found by breaker.
Now mostly fixed (`433f223`, 2026-12-14) and moved to
`cases/186-arith-untaken-arm.sh`. What still differs at `433f223`:
`$(( 0 ? @ : 2 ))` is `expecting ':'` in bssh and `expecting primary` in dash,
and `$(( 1 ? 2 , 3 : 4 @ ))` is `expecting EOF` in bssh and `expecting ':'` in
dash. `$(( 1 ? @ : 3 ))`, `$(( 1 ? 2 : @ ))` and `$(( 1 ? 2 , @ : 4 ))` word
alike in both.

Measured 2026-12-14 at HEAD `b138c40` (dash 0.5.12):
`arith-skipped-branch-comma.sh` -- a comma in a `?:` arm that is not taken.
dash parses the whole expression before evaluating it (as
`arith-lazy-branch.sh` records for junk), so the comma is an error in an arm
it never evaluates: `$(( 0 ? 1, 2 : 3 ))` is `expecting ':'` and
`$(( 0 ? (1, 2) : 3 ))` and `$(( 1 ? 2 : (3, 4) ))` are `expecting ')'`,
exit 2; bssh prints 3, 3 and 2. Found by breaker while checking the comma
fix of `1e4deef`.
Now fixed (`433f223`, 2026-12-14): all three word and exit as dash does, and
the script moved to `cases/186-arith-untaken-arm.sh`.

Measured 2026-12-14 at HEAD `4b9747d` (dash 0.5.12, bash --posix):
`param-quoted-brace-backslash.sh` -- a backslash before `}` inside a
double-quoted `${x:-word}`, `${x-word}`, `${x:=word}` or `${x:+word}` is
removed by dash and bash --posix (`"${x:-a\}b}"` is `a}b`) and kept by bssh
(`a\}b`). Unquoted the two agree (`a}b`), as they do for the pattern
operators (`${x#a\}}`). Found by breaker.

Measured 2026-12-14 at HEAD `fc296c1` (dash 0.5.12): a parse error in a
sourced file names dash's outer line number differently. The wording and the
status agree (`. FILE: Syntax error: ...`, exit 2), but the outer number does
not: dash reports the error's line inside the included file (the line count up
to the error: `if\n` is `2:`, `if\necho q\n` is `3:`,
`:\n:\n:\n:\nif\n` is `6:`), wherever the dot sits (line 1, 7 or 10 measured),
while bssh names the dot's own line (`1:`, `10:`). Reproduce:
`printf 'if\n' > /tmp/i.sh; printf '. /tmp/i.sh\n' > /tmp/c.sh;
dash /tmp/c.sh; bssh net /tmp/c.sh` (dash `2:`, bssh `1:`). Found by breaker.

Measured 2026-12-14 at HEAD `139571c` (dash 0.5.12): `arith-error-quotes-expanded.sh`
-- the expression an arithmetic parse error quotes. dash quotes it as it
evaluated it, with expansions replaced (`y=7; echo $(( 1 + $y @ ))` is
`expecting EOF: " 1 + 7 @ "`), bssh quotes the source as written
(`" 1 + $y @ "`). Same line and status 2 in both; `${y}`, `x[$y]` and
`x[$(echo 3)]` differ the same way, an unset name agrees. The text comes from
`arithmSource` in `shellquirk/mvdan/expand/arith.go`, which slices the
program source instead of the evaluated string. Found by breaker while
attacking `139571c` (subscripts reject as dash does); subscripts inside
`${x:...}` offsets, `let`, `for ((...))` and nested `$(( ... $((x[1])) ... ))`
all agree with dash in line and status, only the quoted text differs when an
expansion sits in the failing expression.

Re-measured 2026-12-14 at `0c9147a`: bssh's evaluation is right, and the
wording differs mostly where dash expanded further before it reported. dash
expands every `$...` in the expansion first, even past the token it could not
read (`1 @ $y` is `expecting EOF: " 1 @ 7 "`, `@ $y` is `expecting primary: " @ 7 "`),
so a later `$(( 1/0 ))` or `${x:?boom}` wins over an earlier junk token and
its side effects happen; bssh stops at the first error. An error inside a
nested `$(( ))` (`1 @ $(( $y + ))`) is dash's inner error
(`expecting primary: " 7 + "`) and bssh's outer one
(`expecting EOF: " 1 @ $(( $y + )) "`), and a bad value
(`y="1 + "; $(( 1 @ $y 2 ))`) is dash's `expecting EOF` and bssh's
`expecting primary`. A reason to leave it: matching dash exactly would mean
expanding everything before reporting, which changes which error is printed
and what side effects run.

Partially fixed 2026-12-17: a runtime arithmetic error now quotes the
expansion as evaluated, as dash does (`y=0; echo $(( 1 / $y ))` is
`division by zero: " 1 / 0 "` in both): `arithmExpanded` in
`shellquirk/mvdan/expand/arith.go` replaces each expansion in the source
slice with its expanded text. A parse error still quotes the source as
written, because bssh parses the line before it runs it and has no expanded
text at that point (`1 + $y @` stays `" 1 + $y @ "`); the case file and its
probes record that remaining gap.

Resolved 2026-12-15: `arith-quoted-word.sh` -- a quoted word in an
arithmetic expression. bssh now rejects a quote in an arithmetic word as
dash does (`expecting primary`, or the innermost construct's word after a
value), with a Go table in `internal/session/fatal_test.go` and
`tests/corpus/cases/22-arith-quoted.sh`. Remaining, not resolved: an
arithmetic error inside a subshell (`( echo $(( x[1] @ )) )`) ends bssh but
not dash, which prints the error and goes on; see the wall.

Measured 2026-12-15 at HEAD `8c415de` (host dash 0.5.12, one-machine
`alpha.net`): `alias-messages.sh` and `getopts-diagnostics.sh` were moved
here from `cases/189`/`190` because the CI's alpine dash 0.5.13.5 disagrees
with 0.5.12. `alias-messages.sh`: `alias ll` lists `ll='ls -l'` in bssh, dash
0.5.12 and `bash --posix`, and `'ll=ls -l'` in 0.5.13.5. `getopts-diagnostics.sh`:
`getopts :ab: o -b` reads the operand as an option in bssh and in 0.5.13.5
(`o=[:] st=0 arg=[b]`), while 0.5.12 ignores the operand (`o=[?] st=1
arg=[]`); every other line matches both dashes. Each header now says which
dash it matched.
Measured 2026-12-16 at HEAD `8fd9aad` (breaker; dash 0.5.12 on the host and
`bash --posix`, one-machine `alpha.net`):
`func-return-in-trap.sh` and `src-return-in-trap.sh` -- a `return` in a
function or a sourced file that a trap body calls ends that function or file
in dash and bash --posix, and the trap continues, seeing the return's status
(`body|trap-after 9`); bssh runs the rest of the function or file and the trap
sees 0 (`body|func-after|trap-after 0`, `body|src-after|trap-after 0`). It
holds through a nested function, a signal trap, a trap set inside a function
and a subshell's EXIT trap. It is not that the body ends: a `return` written
directly in the trap body does end it (cases 205-207 fixed that), and bssh
matches those. The remaining bug is a return inside a function or dot losing
its stop and status only while a trap is being handled.
Measured 2026-12-16 at HEAD `f002fd3` (builder; dash 0.5.12 on the host,
one-machine `alpha.net`): `arith-subshell-continues.sh` -- an arithmetic
parse error inside a `( )` group, a pipeline element or a command
substitution ends the whole bssh script (exit 2, nothing after it runs),
while dash prints the error, ends only that subshell and carries on
(`after 2`, `after 0` for the pipeline, exit 0). The existing
`arith-subshell-fatal.sh` covers the `( )` case; this covers all three
forms. A runtime error (`1/0`) in the same places is not fatal in either
shell, and at top level both shells end on the parse error. Not yet
resolved. Re-measured 2026-12-18 at `4c0785c` (builder, dash 0.5.12): still
diverges; the case now runs all three forms and the note beside it
(`arith-subshell-continues.finding`) has the cause.
Measured 2026-12-17 at HEAD `1f2aebf` (breaker; dash 0.5.12 on the host,
alpine's 0.5.13.5 checked for the first probe, one-machine `alpha.net`):
`arith-empty-operand.sh` -- an empty expansion where dash still wants an
operand. dash parses the expanded text, so `$y` (unset or empty) leaves `1+`
with no right operand: `expecting primary: "1+"`, exit 2. bssh drops the
empty expansion and the mvdan parser reads `1+` as 1 (exit 0), and `2 * $y`
is 0 where dash errors. With an operand after it (`1+$y+2` is 3) both agree.
In a script the probes are fatal in dash and harmless in bssh, so it is one
file of lines, not a case.
Measured 2026-12-18 at HEAD `f7681d5` (breaker; dash 0.5.12 on the host,
one-machine `alpha.net`): `arith-error-in-sourced-file.sh` -- an arithmetic
error in a sourced file is reported by bssh against the outer script's
text: it names the outer script and quotes garbage sliced from it at the
sourced file's offsets (`"n/sh\n"`), where dash names the sourced file and
quotes the expression. Same for a plain assignment and any path form; a
correct expression in the sourced file runs fine, so only the error text
is wrong. The expander's Source is the outer script's text. Pre-f7681d5
binary behaves the same. `export-error-still-lists.sh` -- `export ${x?}`
(or `export $x` under `set -u`) prints the error and then bssh still prints
the whole `export -p` listing to stdout, dash prints nothing; both exit 2.
The declaration loop reaches the listing branch after the error. Its
listing format is already `export-p-format.sh`'s divergence.
Measured 2026-12-21 at HEAD `340fc8b` (breaker; dash 0.5.12, one-machine
`alpha.net`): `dot-args.sh` -- `. FILE a b` gives the sourced file no
positional parameters in dash (`in lib:   0`: it ignores the dot's
arguments) while bssh makes them `$1 $2` with `$#` the dot's own (`in lib: a
b 2`). The caller's parameters are restored after the dot in both (`after: x
1`). POSIX specifies bssh's behaviour; dash does not implement it. Recorded,
not asserted: which one the corpus follows is builder's call.
Measured 2026-12-22 at HEAD `b9dc1e9` (builder; dash 0.5.12, one-machine
`alpha.net`): `bash-only-builtins.sh` -- the bash-only builtins bssh keeps
from mvdan's interpreter. dash has no such command (`NAME: not found`,
127); in bssh `bind`, `fc`, `compgen`, `complete`, `compopt`, `caller`,
`logout` and `suspend` say `NAME: unsupported builtin` (2), `disown` says
`No current job` (2), `shopt` and `dirs` exit 0, `pushd` and `popd` 1. Kept
here like `set-options.sh`'s `shopt`: the builtins are a deliberate bash
inheritance, only the "unsupported builtin" wording and status are bssh's
own. No fix unless the owner wants dash's plain not-found.

`history` left that family: it is now bssh's own builtin over the shell's
history list (the list the interactive line editor walks with Up/Down). It
lists numbered entries, `-c`/`-d`/`-s` edit them, `-p` expands `!n`, and
`-a`/`-n`/`-r`/`-w` read and write the history file. See
`history-builtin.sh`, kept here because dash still has no such command
(`history: not found`, 127), not because bssh is wrong. `history` is the
owner's real use (usage class `7e1a4a29`).
