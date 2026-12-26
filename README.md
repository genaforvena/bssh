# bssh

**SSH to a network, not to a machine.**

You own a few computers. With `ssh` you pick one, log in, and everything else
is somewhere else: a different terminal, `scp` for every file, a different
shell history. With `bssh` your machines behave like one machine: every
machine's files appear under `/<name>`, a path to a program decides where it
runs, and you stay in one shell.

```console
$ bssh home
$ ls /
alpha  beta  gamma
$ cd /beta/tmp
$ /alpha/home/me/build/tool input.wav    # /alpha/... runs on alpha, reads and writes on beta
$ uname -s                               # runs on beta: a bare command runs where cd put you
$ /home/me/bin/tool                      # no /NAME: a path on the machine you typed on
$ cp /gamma/var/log/app.log .            # no scp: gamma's files are right there
```

There is no server, no daemon and nothing to keep running. It is plain SSH
underneath, and when you close the session every mount and socket is gone.

## Try it in two minutes

You need a Go toolchain to build it, and `ssh` access to your other machines.

```console
$ git clone https://github.com/genaforvena/bssh && cd bssh
$ tools/install.sh                       # builds the newest CI-passing commit into ~/.local/bin (BSSH_INSTALL_DIR moves it; needs the GitHub CLI logged in)
$ bssh new home                          # an empty network called "home"
$ bssh add home laptop local             # this machine
$ bssh add home alpha me@alpha.lan       # another machine, reached over ssh
$ bssh remove home alpha                 # take a machine out again
$ bssh join home                         # one-time setup, the owner's act: admin rights and a password per machine
$ bssh join home --sudo                  # same, forcing sudo even when started as root
$ bssh home                              # you are in
```
`join` refuses a `/<name>` that already exists on a machine before it creates
anything, and says the ways out: rename the member in the network file, or
empty that directory and join again. It is usually a member's home directory,
since machine names are often user names.
Rerun `tools/install.sh` to update: it installs the newest commit whose CI
passed, keeps the previous copy as `bssh.prev`, and `bssh --version` prints the
commit you are running.

`tools/install.sh` puts `bssh` in `~/.local/bin`; if your shell says `bssh:
command not found`, add that directory to `PATH` (or call the full path).
A bare environment such as `env -i PATH=/usr/bin:/bin` has the same problem,
since that PATH does not hold bssh: keep the install directory in the `PATH`
you pass, or call bssh by its full path (`~/.local/bin/bssh`). `docs/daily-use.md`
has the details.

`bssh show home` tells you, for each machine, whether it answers right now and
whether it is joined. Machines are checked at once and each gets two seconds.
A member that answers and then lacks a `/<name>` entry is `not joined`, with
the entries missing and what to run (`bssh join NAME`, or from a wake the
owner's shell, since join is the owner's act there).
A member that does not answer is `unreachable (<reason>)`, with its joined
question left as `joined not checked`: bssh did try, the check got no answer
(refused, timed out or no route) or the machine's ssh refused the check
before it ran (a policy that allows ssh only in its own containers, a refused
key), and nobody asked the machine, so "not joined" would be a guess; the
next run checks it again. The reason on that line is the member's own answer,
not the check's: the check is shared by the whole network and returns its
first failure, so it can name another member, while a plain command to this
one says why it did not answer (`(refused)`, `(timed out)`, `(no answer within
2s)` when the two-second bound cut it). If the check fails for another reason
(a dead mount, a refused join script), the member's own answer decides: if it
answers, the member is `reachable` and the line keeps the check's text; if it
does not, nothing connected and the line is `unreachable (<reason>)` with the
plain command's reason. Because the
check is the network-wide join check, the text after `joined not checked:`
is about the first member it asked
(`checking me: ...`), not always the member on that line -- so a member that
itself answers is `reachable` even when that text names another member's
timeout, a check cut by the two-second bound reads `checking me: no
answer within 2s`, and an ssh refused before the check ran (a policy that
allows ssh only in its own containers) reads
`checking me: ssh was refused before it ran; run bssh join me there` when me
answers. When me does not answer a plain command either, the line is the bare
`joined not checked`: me's own line already says why, and a join there would
fail too, so neither is repeated. A command that
touches that machine puts the same state in its own words,
`<name> is offline` (`bssh: cat: alpha is offline`), so read `unreachable` in
`show` and `alpha is offline` from a command as one state: show's check got no
answer, which is exactly what the command then reports.
A member whose `/<name>` is mounted but dead is named as that mount, with the
unmount, before bssh dials: `show` reads that way whatever ssh would say,
since reaching the machine would not clear the mount.

On this machine the `/<own name>` link `join` makes is
read too: a member without it is `not joined: /<name> missing, but commands
that stay off /<name> run`, since commands that never touch `/<name>` work
while `cd /<name>` or a path under it fails. With several members the list is
per pair instead (`not joined: me:/me2, me2:/me missing; run bssh join demo`)
and reads the same: what stays off a missing entry runs. A light member (a router, a phone) is never joined, so its line names the reason ssh gave
instead: `unreachable (refused)`, `(timed out)`, `(no answer within 2s)`,
`(no route to host)`, `(unknown host name)`, `(cannot agree on key exchange,
host key or cipher)` (an old member whose ssh offers only what yours dropped),
or `(permission denied, the key was refused; run bssh join NAME)`. A network
is just a text file, `~/.config/bssh/home.net`, one machine per line in lookup
order:

```
laptop local
alpha me@alpha.lan
```

## Building a network without a machine

Building a network touches no machine, so it works anywhere: in an automated
session (a wake, where `BSSH_NO_JOIN=1` is set) `new`, `add` and `remove` are
refused only for the owner's real network, and are fine with `BSSH_CONFIG_DIR`
pointing at a scratch directory:

Ran this before? Start clean first -- `new` will not replace an old file:

```console
$ rm -rf /tmp/bssh-test
$ BSSH_CONFIG_DIR=/tmp/bssh-test bssh new demo
$ BSSH_CONFIG_DIR=/tmp/bssh-test bssh add demo laptop local
$ BSSH_CONFIG_DIR=/tmp/bssh-test bssh remove demo laptop   # and take one out again
$ BSSH_CONFIG_DIR=/tmp/bssh-test bssh show demo
$ BSSH_CONFIG_DIR=/tmp/bssh-test bssh demo 'echo hi'   # one member, on this machine: works
```

To start over, delete the network's file (or use another name): `rm
/tmp/bssh-test/demo.net` makes `bssh new demo` work again -- a directory is
not enough, an old `demo.net` in it is what `new` refuses to replace.

Unset `BSSH_SKIP` first: a member name left over from another network is
reported on every command (`unset BSSH_SKIP`; an empty value, `BSSH_SKIP=`,
skips nothing and is fine).

`join` is always the owner's act in such a session, so a scratch network of
one member (this machine) runs commands as it is. Add a second member that
answers -- even another name for this same machine (`... local`) -- and its
`/<name>` is missing: `bssh demo 'echo hi'` still runs, but a path under that
member fails and names join (`cannot create /beta/x: beta is a machine of
demo, but /beta is not here`; `cd /beta` says `cd: /beta: No such file or
directory (beta is not joined: /beta is not here, so run `bssh join demo`
first, then `cd /beta` runs commands there)`). A command runs once, not on every
member: a bare name runs on the member holding the current directory (looked up on
the others in network-file order only if it is not there), so two members that are
one machine give one line of output, and they differ only in their `/<name>`
paths. A bare `bssh demo` shell (or a script on stdin)
says it once before it starts: `demo is not joined yet (... missing); run bssh
join demo`. Outside a wake, `join` sets the members up. A member that does not
answer is left out as usual (rule 6), so a network whose other members are down
still runs on this one.

Extra words after the command are its arguments, not machine names:
`bssh demo hostname me me2` runs `hostname` once (on this machine) with `me`
and `me2` as arguments -- here the system `hostname` program prints its usage
and exits 255 -- and never runs anything on `me` or `me2`. To run a command on
one member, put it after `cd /<member>` inside the quoted line:
`bssh demo 'cd /me2 && hostname'` (in a scratch network that member must be
joined first, as above).

`BSSH_CONFIG_DIR` also takes a leading `~` or `~/`, expanded to your home
directory as a shell would (`BSSH_CONFIG_DIR=~/bssh-test` is
`$HOME/bssh-test`, even when quoted); `~user` and a `~` elsewhere are left
alone.

## Using it instead of ssh

| You used to type | You type now |
|---|---|
| `ssh alpha` | `bssh home`, then `cd /alpha` (an interactive shell: with no terminal, `bssh home` reads stdin as a script, so for one command use `bssh home 'cd /alpha && CMD'`) |
| `ssh alpha uname -s` | `bssh home /alpha/bin/uname -s` |
| `ssh alpha 'make -j4'` | `bssh home 'cd /alpha/src && make -j4'` |
| `scp alpha:report.txt .` | `bssh home 'cp /alpha/home/me/report.txt .'` |
| `ssh alpha vi notes.txt` | `bssh home vi /alpha/home/me/notes.txt` |
| run a script on one machine | `bssh home deploy.sh one two` |

`bssh home COMMAND` returns the command's exit status like `ssh` does, so it
works in scripts, cron jobs and systemd units: no terminal, no prompts. The
full walk-through, case by case, is [docs/daily-use.md](docs/daily-use.md).

`bssh home FILE one two` runs FILE as a script with `one` and `two` as its
`$1`, `$2` and `$#`, as `sh FILE one two` would.

`bssh` takes no flags after the network (no `-c` like ssh: quote the whole
line instead, and the error says so). A dash-leading word in the network slot
is answered as what it is, not as a missing machine: `bssh -c 'echo hi'` says
`no network -c (-c is not a network: bssh takes a network name first, and for
a shell command line use bssh NETWORK 'sh -c "..."'; ...)`, and any other
dash word names `bssh NETWORK 'PROGRAM WORD ...'` instead, since `sh` takes
only `-c` (and not ssh's `-L`: bssh has no port forwarding, and the error says
so). After the network the same holds: `bssh home -c '...'` names
`bssh home 'sh -c "..."'`, any other word names `bssh home 'PROGRAM WORD
...'`, since `sh -L` writes `Illegal option -L`, and `-L`, `-R` or `-D` says
bssh has no port forwarding, as in the network slot, with or without a spec
attached (`-L8080:host:80` is matched too). A `--` is dropped in two
places, as ssh does: before the command word (`bssh -- home` is `bssh home`)
and after the network (`bssh home -- uname -s` is `bssh home uname -s`). A
command's own arguments keep it: `bssh show -- demo` is show with two
arguments, and says so.

`-h`, `--help` and `help` print the command list, and after a command word
they are that command's help: `bssh show --help`, `bssh add -h` and `bssh
join --help` all print the usage instead of reading `--help` as a network or
member. `usage` keeps its own flags (`bssh usage --help` lists them). A `--`
ends the help scan, so `bssh show -- --help` is not help: show gets both
words as arguments and refuses the dash-leading one by name (`no flag --`).
Before the command word `--` is dropped, as above, so
`bssh -- show` is `bssh show`. After the network, `-h` belongs to the
command, as any other word: `bssh demo -h` is `bssh: "-h": no command`.

A mistyped command is named before the machine reading: `bssh shwo home` leads
with `did you mean 'bssh show'?`, since a swapped pair of letters is one typo.
`add` and `remove` take the network first, and say so when the two are the wrong
way round: `bssh remove me2 demo` adds `did you mean 'bssh remove demo me2'?`
when `me2` is not a network but the second word is one.

Every run also appends one line to a private usage log (`bssh usage` reads
it): time, who ran it, network, command words, exit code, duration and the
first error (the run's own, not bssh's notices: an offline member or a
"running on" line is a warning, kept only when nothing else was printed). It
never holds file contents and never changes a run's output.

## The rules

1. **One tree.** Every machine's whole filesystem is at `/<name>`, with the
   permissions of the account you connect as. The tree starts at `/`, not at a
   home directory: alpha's home is where it is on alpha (`/alpha/home/me` if
   that is the path there), and `~` is the home of the shell running the
   command (`$HOME`), never a `/<name>` path. On the machine you type on,
   `/<own name>` is `/` itself once joined (a symlink), so `/alpha/tmp` there is
   `/tmp`; before `join` there is no `/<name>` at all, even for it. A program
   path under that name says so when it is missing: `/alpha/hostname` is
   `bssh: "/alpha/hostname": no command (/alpha is / on alpha, so this is
   /hostname, not a program: for a command, cd /alpha and run it, or type its
   real path)`, and before `join` the same line drops the `/alpha is /` claim
   and names the members to stand on: `no program at /alpha/hostname: a path
   is not a command here -- cd /<machine> (alpha, beta) and run it there, or
   run the program by a path under the machine that has it`. Dropping the
   leading slash is only offered for a one-word rest (`/nosuchprogram`:
   `drop the leading slash to run nosuchprogram, ...`): `alpha/hostname` with
   a slash in it is a relative path, which is no command either -- when its
   first element is a member, the line names the absolute spelling instead
   (`alpha/hostname`: `alpha is a machine of home, not a directory here: for
   a path on it, use /alpha/hostname; or cd /alpha and run it there`, and a
   member left out of the session says it does not answer now). When the
   first element after `/<own name>` is a shell builtin, no program can live
   there, so the line says to run it by itself: `/alpha/command/x` (also
   `/command/x` on alpha) says `command is the shell's own command, so run it
   by itself (command ...), not by its path`. A missing program with a
   leading slash under no member at all gets that second line too
   (`/nosuchprogram`), since the slash is either a real path or a command
   typed with one; the members it names are the ones that answer. When the
   first element is the network's own name, dropping the slash would name the
   network as a directory, so the line says that instead: `/home/someone/x`
   gets `home is the network, not a directory: run the program itself, or cd
   /<machine> (alpha, beta) and run it there`.
   A `/<name>` that is a plain directory holding old files (no mount, no bssh
   line: `mountpoint /alpha` says it is not a mountpoint) is a leftover, and a
   plain shell there serves those files as if they were alpha's. `bssh show
   home` names it on alpha's line, and so does a command that touches alpha
   while it is offline; when alpha answers, start a session, which mounts
   alpha over it, and when it does not, the line says so instead: alpha does
   not answer, so it cannot be mounted over; until alpha is up, look at what
   it holds from a plain shell on the driver, outside bssh, before deciding
   anything about it (a removal is your decision after looking). Inside bssh
   you cannot look: while alpha is offline, `ls /alpha` and `cat /alpha/old/f`
   fail with a short version of that line (the member, and that /alpha is a
   leftover to look at from a plain shell), `cd /alpha` fails with the whole
   line, and a redirect (`echo hi > /alpha/x`) with the whole line after
   dash's `cannot create`. The line itself names what is there
   (`ls /alpha: tmp/, x`), from a plain shell on the driver, outside
   bssh, where /alpha is just the directory.
   Only your own directory is named: `/home` or `/tmp` at a member's name
   belong to the system.
   An `Input/output error` on a `/<name>` path from an ordinary command
   (`ls -la /` prints `ls: cannot access '/alpha': Input/output error`, with
   no bssh line) is a dead mount left by a crashed session, not a sleeping
   machine: run a command straight on it (`bssh home 'cd /alpha'`) for the
   line that names it and says to unmount, or `fusermount3 -uz /alpha`.
2. **A path to a program picks the machine.** `/alpha/.../tool` runs on alpha
   wherever you stand.
3. **A bare name follows where you are.** `tool` runs on the machine that holds
   your current directory, else on the first machine in the file that has it,
   else `bssh: "tool": no command (no such command "tool", and no such machine
   "tool", on home: check the spelling, or cd /<machine> and run it there;
   bssh show home lists the machines)` (127). Typing a machine's own name as a
   command leads with the machine (`bssh: "alpha": alpha is a machine of
   home, ...`), and is told how to run there instead:
   `cd /alpha` when `/alpha` really
   is the member's tree (writing there needs a writable path: your files go
   under `$HOME` on that machine, not `/`), `but /alpha is not here: run bssh join home
   first, then cd /alpha runs commands there` when it is not joined (in a mind's
   wake, which refuses join, it adds `(join is the owner's act here,
   BSSH_NO_JOIN=1: run it from the owner's shell)` after the command), and `left out of
   this session: it does not answer now` for a member that is offline or left
   out by `BSSH_SKIP` (verbs agree with a list of several: `alpha, beta were
   left out ..., not checked: they do not answer now`; a light member not
   mounted yet is told its `cd` takes the mount on first use). A bare name no
   machine has names the machines that were left out, so the line never claims
   a machine without them was searched: `(no such command "tool", and no such
   machine "tool", on home: beta was not checked (it does not answer); check the
   spelling, or cd /<machine> and run it there; bssh show home lists the
   machines)`, with `(skipped)` after a member
   `BSSH_SKIP` left out (the reason is the skip, and the fix is to unset it).
   The network's
   own name (`home ls`, ssh's form) is told to run the command itself, and
   `home/command` (a slash but no leading one, so a name to look up) says
   `home is the network, not a member: home/command is no path -- run
   command, or bssh home command to run it there` -- with a member's name
   after it: `beta is a machine of home, not a path: cd /beta runs commands
   there, or bssh home beta`. A
   bare name that is no network either is read as a machine you meant:
   `bssh nosuchmachine hostname` says `no machine nosuchmachine in home (home
   has laptop, alpha; bssh show home lists them)`, naming the first network's
   machines (home sorts first). NETWORK:MACHINE is no form either:
   `bssh home:beta uptime` says `home:beta is not a form bssh takes: run on
   the member with 'bssh home "cd /beta && CMD"' (/beta is its whole
   filesystem)` when both halves are real (otherwise it keeps the machine
   line above). `bssh router ls`, when router is both a
   network and a member of it, opens the network and runs `ls` on router: its
   output and exit status are router's, not this machine's. A command that
   already stands on the member runs as typed, and only a whole path word
   counts: `cd /router && ...`, `/router/bin/ls`, `cat /router/etc/hostname`
   (quoted ones too). A mere mention is not its tree -- `http://router/`,
   `/routerx`, `/router-old` -- so the command is still routed there rather
   than run here with this machine's answer read as router's. When the name
   is a member of a network, the line is that reading, not `no network`:
   `beta is a member of home, not a network: run on it with 'bssh home "cd
   /beta && CMD"' (/beta is its whole filesystem)`, and a run that opens a
   network puts what `bssh show` would say about that member right now in
   place of the suggestion when it does not answer: `beta is a member of
   home, not a network: unreachable (refused); once it answers, run on it
   with 'bssh home "cd /beta && CMD"' (/beta is its whole filesystem)` -- so
   an offline machine is not read as no such machine, the suggested command
   is not typed into a failure, and neither fact is buried in parentheses. A
   program path under a machine the network does not have says so: `bssh:
   "/nope/bin/ls": no command (nope is not a machine of home: it has alpha,
   beta; bssh show home lists them, and /nope/bin/ls does not exist)`. The
   program word is the one named even when it has arguments: `/nope/count.sh
   /nope/five.txt` gives that line about `/nope/count.sh` (127), never an
   argument's file error.
   A plain path under such a name says so instead of blaming the file:
   `cat /nope/etc/hostname` is `bssh: cat: /nope/etc/hostname: No such file or
   directory (nope is not a machine of home: it has alpha, beta; bssh show
   home lists them)` (1), and the command does not run; `cd /nope/x` says the
   same after `cd:` (2). The line leads with the ordinary error for the path,
   as any shell words it, and keeps the machine list in parentheses: the
   name may be a mistyped machine, but the file may just as well be missing
   under a directory that is not there, so it never claims only the first.
   `test`, globbing and `ls`
   on a directory of that name do not catch it: `/nope` alone is an ordinary
   path while /nope is a real directory somewhere (`cd /nope` says `can't cd
   to /nope`, 2); a bare name that is no directory anywhere and no member
   says which machines there are, as a path under one does (`cd /nope` is
   `cd: /nope: No such file or directory (nope is not a machine of home: it
   has alpha, beta; bssh show home lists them)`), and one edit off a member's
   name gets `did you mean`: `cd /alpa` is `cd: /alpa: No such
   file or directory (alpa is not a machine of home: did you mean alpha? it
   has alpha, beta; bssh show home lists them)`. A program's own argument
   keeps its ordinary line (`cat /nope` says only `No such file or
   directory`), and a program's program text is no path either: awk's
   program, sed's script and grep's pattern are not read as machine names,
   whether given as the first operand or by `-e` (also the long
   `--expression`, `--regexp`), so `awk /nope/ file` and
   `sed --expression /nope/p --expression /nope2/p file` run as they do
   locally and the hint is for their file operands. A pattern file is
   different: `-f FILE`/`--file FILE` (or `-fFILE`, `--file=FILE`) is a
   path the program opens, so `grep -f /nope/x file` is checked like one.
   A shell's words are not paths either: after `sh -c CMD`, the next word is
   `$0` and the rest are `$1`, ... (`sh -s` reads stdin, the words are the same
   parameters), and none is opened, so `sh -c 'echo hi' /nope/x.sh` prints
   `hi`. A script word (`sh /nope/x.sh`) is the shell's own to open: it fails
   with the shell's line and status 2, not bssh's machine hint and 1.
   A flag's value is a
   setting, not a path, too: grep's context count, match limit and device or
   directory action (`-A 2`, `-m 1`, `-iA2`, `--after-context 2`, `-d skip`),
   awk's `-v x=1`/`-F:` and their long forms (`--assign`,
   `--field-separator`); `ln -t DIR` is the exception, since DIR is the
   directory the links go in and is checked like a path, while `-S SUFFIX`
   only names a backup suffix. A program named by a
   relative path (`./count.sh`, `sub/x`) is looked up from your current
   directory, which the line names: `./count.sh` is `no command (no
   program at ./count.sh: a path is not a command here -- it is looked up
   from /where/you/are: check that directory, or cd /<machine> (alpha, beta)
   and run it there)`. A program
   that exists but cannot run (a directory, a file without the execute bit)
   is `bssh: "tool": Permission denied` with 126, as in `sh`. A real top-level
   directory of that name, or one on a local member, is still an ordinary
   path.
4. **bssh says where a command ran** whenever that was not where you stand.
5. **One machine behaves like plain `sh`, as far as the corpus reaches.** The scripts in
   `tests/corpus/cases/` are checked for the same output in `sh` and in bssh, apart from the
   `/<machine>` prefix being available; a case states the behaviour in its first comment lines.
   Scripts bssh does not yet match are kept in `tests/corpus/known-divergence/`, one per
   behaviour, each with what `sh` and bssh do: mostly bash extensions bssh still accepts (brace
   expansion, `$'...'`, `$[...]`, `${x:2}`, `echo -e`/`-n`, and `${!x}` when `x` names a
   variable: bssh expands it, or lists names by prefix for `${!x*}`, where dash is always
   `Bad substitution` (an indirect expansion that names nothing is now dash's `Bad
   substitution` too, since 520d39b); an alias is rescanned as dash does -- a
   chain ends at its last alias, a loop stops at the alias already being read, a value ending in a
   blank checks the next word -- since 2026-12-15), plus status
   differences such as the `export -p`/`set -o` listings, `shopt` (a bash builtin bssh keeps), a
   builtin's write-error wording on stderr (the builtin's name once in bssh, twice in dash), a parse
   error in `$(( ))` ending the script in bssh where dash carries on: bssh parses the whole script,
   dash one command unit at a time. Since `fb7e54e` a line's statements before the error still run,
   as in dash (`echo before; echo $((1+))` prints `before` in both). Inside a subshell, a pipeline
   element or a command substitution dash ends only that unit and bssh still ends the script
   (`( echo $((1 +)) ); echo after` prints `after 2` in dash, nothing in bssh), and an arith error in a
   body that never runs is eager in bssh: `f() { echo in; echo $((1+)); }` alone is exit 0 in dash
   and exit 2 in bssh, and an EXIT trap that runs
   in bssh after a successful `exec`
   (dash and bash do not run it: the exec replaces the shell), a `?:` wording gap: a bad token
   in the true arm, or after a comma, is worded differently (`$(( 0 ? @ : 2 ))` is
   `expecting ':'` in bssh and `expecting primary` in dash; `$(( 1 ? 2 , 3 : 4 @ ))` is
   `expecting EOF` in bssh and `expecting ':'` in dash; a subscript inside a ternary's
   arm, or a nested ternary, now words as dash does, since 2026-12-18), an integer gap: a
   literal past the int64 range
   (`$(( 9223372036854775808 ))` is `-9223372036854775808` in bssh and clamped to
   `9223372036854775807` in dash, where every later operation works on the clamped value).
   A malformed number (`1.5`) is worded `expecting EOF` in both, since 2026-12-18.
   `f(1)` and `(f(1))` are dash's own words now
   (`expecting EOF` and `expecting ')'`): a name followed by `(` is a zsh math call
   only in zsh. The `getopts` scan follows dash since 2026-12-15 (a joined
   group advances one letter per call, `set --` and `shift` restart it, a function body starts at 1
   and restores the caller's). `getopts` with fewer than two operands is dash's
   `Usage: getopts optstring var [arg...]` (status 2, not fatal). A write to `OPTIND` with a value
   which is no number is dash's fatal `Illegal number` (status 2, script and line named) for an
   assignment, a command prefix, `export`/`local` (which name themselves) and `unset`, which keeps
   the old value.
   A quoted word in `$(( ))` is dash's error, not a value: dash never accepts a quote there
   (`$(( '1' ))` is `expecting primary`), and bssh says the same since 2026-12-15. A `BASE#DIGITS`
   literal (`2#101`) is not a number either, as in dash, which reads the base and stops at the
   junk: bssh and dash both word it `expecting EOF`, since 2026-12-16.
   An arithmetic error quotes the expression as dash does, between double quotes,
   with the same line and status 2: a runtime error quotes it as evaluated, expansions
   replaced (`y=0; $(( 1 / $y ))` is `division by zero: " 1 / 0 "` in both), while a
   parse error still quotes the source as written (`y=7; $(( 1 + $y @ ))` is
   `expecting EOF: " 1 + $y @ "` in bssh, `" 1 + 7 @ "` in dash, which parses after
   expanding; see the known-divergence README). A readonly assignment is the exception:
   dash prints it bare (`i: is read only`), without the expression, and so does bssh.
   A syntax error in an expression
   held in a variable (`x="1 +"; $(( $x ))`) is worded as dash words it
   (`expecting primary: " 1 + "`) for the errors the mapping knows; the rest keep
   bssh's own `VALUE: arithmetic syntax error in expression` (see the
   known-divergence README).
   A redirect that cannot open its file says why in dash's words, naming the path as typed
   (`cannot create FILE: File exists`, `cannot open FILE: No such file`, `File name too
   long`), not Go's `open FILE: reason`; a failed `$(<FILE)` is one such line and leaves
   the substitution's status at 2, as dash's does, so `x=$(<missing)` fails and errexit acts.
   A syntax error also exits 2 with dash's words: a script file is named as dash names it,
   `FILE: LINE: Syntax error: ";" unexpected` (the line is where dash reports it, the line
   after the last one for an error at the end of the input, except an unclosed `${`, which
   dash names on the line its input reader had reached -- `echo ${a x` on line 1 is line 2,
   `echo ${a\n${b` is line 1, and `echo ${a` alone is line 1), and a command line is
   `bssh: LINE: Syntax error: ...`, as `dash -c` words it (`echo a )` is
   `bssh: 1: Syntax error: ")" unexpected`), with no column. Many unclosed
   constructs at the end of the input are worded as dash words them now
   (`${a`, `echo $(`, `echo $((1+`, an unclosed quote: `Missing '}'`, `end of
   file unexpected (expecting ")")`, `Missing '))'`, `Unterminated quoted
   string`); others still differ (`( }` and `if }` add `(expecting ...)` after
   dash's `"}" unexpected`, `((1` asks for `"))"` where dash asks for `")"`,
   `case a in b|` followed by a newline says `newline unexpected` where dash
   says `end of file unexpected`, and `for )` is bssh's `` `for` must be
   followed by a literal `` where dash says `Bad for loop variable`), and a
   parse error in a sourced file names a different line (see the
   known-divergence README).
   The reference shells disagree with each other, and the cases are measured on dash (run.sh
   uses dash when it is installed, plain `sh` otherwise): some kept scripts match dash and
   differ only from `bash --posix`, and some match the alpine container's busybox ash but not
   dash. The directory's README, re-measured against all three up to 2026-12-16, says which
   before you compare.
   A FILE you name runs as a script when it is text (a shebang program, or a script without
   one); an executable binary like `/bin/uptime` is a command word, as with `ssh`.
6. **Machines come and go.** One that is off is left out. A bare shell names it
   at the start (`bssh: alpha is offline`); a command or script names it when it
   first touches it (`bssh: cat: alpha is offline`), and that path fails at
   once, never hangs your shell. `cd /<name>` says more, since it can only
   fail: `cd: /alpha: No such file or directory (alpha is not joined: ...)`
   for a member nobody joined, and `cd: /alpha: alpha is offline (it does not
   answer now, so join cannot help yet; bssh show home lists its state)` for
   one that is asleep -- the state first, so the two are told apart.

A `PATH` entry that is not absolute (`.`, `bin`) is a directory of the
shell's current directory on the machine the name is looked up on, so
`PATH=bin:$PATH tool` and `cd sub && ./prog` work as in `sh`.

## What works today

- Linux machines. They need `sshfs` on the machine you type on; `bssh join`
  checks and says how to install it.
- A **Mac member** with nothing installed on it, served over the ssh tunnel
  (rows 6.0a/6.0b, tested against stand-ins; real macOS hardware is 6.1, still
  with the owner).
- Full-screen programs (`vi`, `htop`, `tmux`) on any machine, with resizing and
  Ctrl-C reaching the right program, also when you log in to your host from
  another computer and run `bssh` inside `tmux`.
- A run ended from outside (`kill`, a hangup, a service stop) is the shell's
  own: a `trap` on it runs and the script carries on, an untrapped one ends
  the running command at once and exits with the signal's status, as a shell
  reports it (128+n), and prints no internal reason: the exit status says what
  happened. Its usage-log line is still written. Ctrl-C (`INT`) is the
  exception, as in an interactive shell: it belongs to the command running, so
  an untrapped one ends that command but not the session, and a `trap` on it
  still runs. A resize signal is ignored unless trapped, as in `sh`. So is a
  kernel-delivered SIGPIPE (a write into a pipe whose reader is gone): it
  never ends the shell and never runs a PIPE trap, as `sh` ignores it in the
  shell itself, and a builtin's write into that pipe is silent (`echo hi |
  false` prints nothing and the pipeline's status is `false`'s), while a
  write to a closed descriptor is still the builtin's `I/O error`. An
  explicit `kill -PIPE $$` is a signal like any other.
- Many sessions at once; ending or killing one never takes another's files
  away. A second session on the same network reuses the mounted tree and the
  process holding it: the last session to end unmounts it. A holder left over
  from a crashed session is cleared before a new one starts, and one that a
  newer holder superseded ends once its last session detaches, without
  touching the newer holder's mount, socket or state.
- A private usage log and `bssh usage` to read it: runs and failures per day,
  each error with an example command (the 20 most common, then how many more),
  the slowest commands and who ran them -- a slowest row is its duration,
  start time, caller, exit code and command, under a header that says how
  many runs it chose from (`slowest: (of 45623 runs)`), so a 28-hour row
  reads as one session that sat open, not a hung command
  (`--since 24h` keeps the last day, `--only WHO` keeps one caller -- the
  `who:` words, `terminal`, `service` or `program` -- and `--last N` lists
  just the recent runs with their callers and exit codes, a failed one with
  the first error the log kept, its long command cut to its last 60 characters
  with a leading `…` -- the network and command name go first, so two such
  commands can read the same, and the full
  line is in the log; alone, `--last` prints only those runs, and `--summary`
  adds the rest of the report; `--last` lists only what `--since` and `--only`
  kept, and a span with no runs in a log that has some says how many the log
  holds and their oldest and newest time; `-last` with one dash is the same
  flag, so `bssh usage -last 10` works too, and a bad count is one sentence,
  not the flag package's dump).
- A machine that is offline or asks for a password gives a clear message, not a hang: a
  session's start dials every member at once, a second at most, so sleeping machines cost
  your command almost nothing. A mount whose process has already ended (no
  FUSE, a member that dropped right after it answered) is given up at once,
  not after its 10 s wait, and its member reads as offline: a path under it
  says `<name> is offline` instead of showing an empty directory, once (a
  command that never touches the member is not told about it; a bare shell
  names it at the start with the other offline members). When the mount left
  a reason, the line keeps it in parentheses (`beta is offline (fusermount3:
  mount failed: Operation not permitted)`), so a local mount failure is not
  read as a sleeping machine.
- A mount a crashed session left behind is named, not hung on: a command
  touching it (or `cd /<name>`) says `/<name> is mounted but not answering (a
  dead mount); unmount it: fusermount3 -uz /<name>, or restart bssh` -- not
  "offline", since the member itself may answer. In a mind's wake
  (`BSSH_NO_JOIN=1`) the line ends `(this session cannot unmount: ask the
  owner)`: unmounting is the owner's act there. For a light member, mounted
  on first use, the mount is checked before the dial: a dead mount is named
  even when the member's ssh does not answer either, since the mount, not the
  machine, is what the path meets. The session that ends it detaches the
  mount lazily instead of waiting on a gone machine.
- One mount point, one network's tree: `/<name>` is one path in `/`, so if a
  session of another network already holds it (a member of the same name
  there), a second network's session is refused, not served the first
  network's files: `/<name> is already mounted by <member>; unmount it or use
  one network`. End the other session first (or `fusermount3 -uz /<name>`).
  A session ending unmounts only the mount it made itself: if its own mount
  was already gone (lazily unmounted after a dead sshfs) and another session
  mounted the same point meanwhile, that other mount stays. The same holds
  for a member's reverse mount (this machine's tree on the member): it is
  reused, and unmounted at the end, only while the member still has it
  mounted, asked over ssh; a member that does not answer counts as not
  mounted, so a session never waits on a machine that went away.
  What a member sees through that reverse mount is this machine's whole
  filesystem minus the `/<machine>` entries bssh mounts there: every
  member's name is left out, its own included, so a member never sees
  itself through this machine and a recursive walk ends (row 4.4). Links
  are followed before that check, so a link into one of those trees reads
  as not found.

What is tested, and what is not there yet, is listed in
[docs/acceptance.md](docs/acceptance.md): every row is one behaviour with an
automated test on throwaway Docker machines, and only `verified` rows are
claimed. Read-only **light members** (a router, an Android phone over `adb`)
work for the tested cases: a light ssh member without `sftp` or `stat`, a phone
over `adb:`, `BSSH_SKIP` to leave members out (a name the network does not
have prints the notice `bssh: BSSH_SKIP names NAME, which is not a machine of
NETWORK: it is skipped` on every run, not an error; `BSSH_SKIP=` empty skips
nothing),
giving up on a stalled one within 30 s,
a listing that costs one round trip per directory (a fifo in it is
never opened), and a member that does not answer left out like any other
offline one.

Not in the first version: Windows machines as members (a Windows terminal is a
fine *client* to log in from), peer discovery, using a machine as an internet exit.

## Safety

- bssh runs as you. It adds no service, leaves no listening port behind after a
  session and keeps no password. `join` is the only step that asks for admin
  rights, once per machine, and the owner runs it in their own shell: from a
  mind's wake (`BSSH_NO_JOIN=1`) `join` refuses with one line and exit 2, and
  so do `new`, `add` and `remove` outside a scratch `BSSH_CONFIG_DIR`, because
  a wake cannot type your password and must not change your real network (a
  scratch directory or network file that is a symlink into your config
  directory counts as your network).
- Everything your account can read on a machine is readable at `/<name>` during
  your session, so join only machines you would let that account log in to anyway.

## More

- [docs/daily-use.md](docs/daily-use.md): day to day, command by command.
- [docs/other-computers.md](docs/other-computers.md): use it from a Mac or a Windows PC (a one-file launcher).
- [docs/design.md](docs/design.md): the rules, how it works, what was decided and why.
- [docs/acceptance.md](docs/acceptance.md): what is done and tested, row by row.
- [docs/operations.md](docs/operations.md): how the repository is built and tested
  (`tests/harness/row-N.N.sh`, Docker, CI).

Found something that does not work as written here? That is a bug in bssh or in
this page. Open an issue with the command you typed and what you got.

Dedicated to the public domain under [CC0 1.0](LICENSE).
