# Using bssh instead of ssh

This page maps the things you did with `ssh` to what you type with `bssh`. The
examples use the network `home` with a machine `alpha`; a real network lists
your own machines in `~/.config/bssh/home.net`.

Which rows of [acceptance.md](acceptance.md) are `verified` decides what has been
tested on real machines; where this page marks something **not verified**, the
command was run only on a one-machine network on the machine I typed on, or not
at all.

## First, once

```console
$ bssh join home        # sets every machine up; asks for a password per machine
```

Run as your ordinary user, `join` uses `sudo` (on a terminal, so the password
prompt can be answered); started as root it needs no sudo, and `--sudo` forces
it anyway, for a root shell where the files should stay the invoking user's.

`join` needs admin rights on each machine once, and a password, so it is the
owner's act, run in their own shell. In a mind's wake (an automated session,
`BSSH_NO_JOIN=1`) `join` always refuses with one line and exit 2, and so do
`new`, `add` and `remove` when they would touch the owner's real network (a
scratch directory that is a symlink to it counts as it); with
`BSSH_CONFIG_DIR` set to a scratch directory they can build a test network
instead (`BSSH_CONFIG_DIR=/tmp/bssh-test bssh new demo`); `join` still refuses,
so a command run on a scratch network works with any number of members that
answer, this machine -- but `bssh show` still says a member is `not
joined: /<name> missing, but commands that stay off /<name> run` (there is no
`/<name>` link until a join). With several members the missing list replaces
that short form: `not joined: me:/me2, me2:/me missing; run bssh join demo`
(each member needs every other's entry, its own included). Read either as: a
command that does not touch `/<name>` runs; any path under it fails (`cd
/<name>`, `cat /<name>/etc/hostname`), naming join as above. The line names the
join for that path.
With two or more members that answer, even when every one of them is `local`
(this same machine), each
member still needs its `/<name>` entry from `join`: `bssh demo "echo hi"`
runs, but a path under a member whose entry is missing fails and names join
(`cannot create /beta/x: beta is a machine of demo, but /beta is not here`;
`cd /beta` is `cd: /beta: No such file or directory (beta is not joined:
/beta is not here, so run `bssh join demo` first, then `cd /beta` runs
commands there)`, or in a wake the same with `(join is the owner's act here,
BSSH_NO_JOIN=1: run it from the owner's shell)` after the command). A bare
`bssh demo` shell -- or a script on stdin -- says it once at the start
instead: `demo is not joined yet (... missing); run bssh join demo` (`bssh show demo
says the same per member, so the two agree; a member that does not answer is
left out instead, so the others still run). A member that answers but has not
been joined is not refused for that: a path under it gets the join line above,
while a member that does not answer is "offline" and gets no join hint (join
would fail too). The missing list
is written `alpha:/beta, beta:/alpha missing`: each `MAIN:/NAME` pair is the
entry `/NAME` that is absent on machine MAIN, so `/alpha` counts as missing
for beta and `/beta` for alpha -- every member needs every other's name,
its own included. With one member it is the short form `not joined: /alpha
missing, but commands that stay off /alpha run` (the `/<own name>` link above).
After `bssh remove demo beta`, alpha's line is again that form: only members listed in the file
are checked. A leading
`~` or `~/` in `BSSH_CONFIG_DIR`
is expanded to your home directory, as a shell would
(`BSSH_CONFIG_DIR=~/bssh-test`), so
a quoted value is fine too.

To start a scratch network over, delete its file and run `new` again: `rm
$BSSH_CONFIG_DIR/demo.net` (or `rm -r` the whole scratch directory). `new`
never replaces an existing file -- there is no `--force` and no `remove
NETWORK` -- so an old `demo.net` with machines in it makes `new demo` fail
with `bssh: new: demo already exists (/path/to/demo.net); pick another name,
or edit it with bssh add demo MEMBER SSH-DESTINATION / bssh remove demo
MEMBER, or delete the file` (exit 1). To keep the machines, use the network as
it is, or `add`/`remove` to edit it.

Unset `BSSH_SKIP` first if your shell has one: a name left over from your home
network is not a machine of demo, so every command on it starts with the
notice `bssh: BSSH_SKIP names NAME, which is not a machine of demo: it is
skipped` (`unset BSSH_SKIP`, or `env -u BSSH_SKIP bssh demo ...`). Nothing is
actually skipped -- demo has no machine of that name -- but the line comes on
every run, so a fresh demo network seems broken when it is not. An empty value
(`BSSH_SKIP=`) skips nothing and prints no line.

It is safe to run a join again after one that stopped (for example at a
password): it finishes the members that are missing and says which were
already done. A member that cannot be reached is named and left out, the
others are still joined, and `join` exits non-zero; run it again later and it
finishes only the one left out (row 9.5, verified).

Check what you have:

```console
$ bssh                  # the networks you have and what to type next
$ bssh networks         # just their names
$ bssh show home        # the file, and for each machine whether it is reachable and joined
$ bssh help            # every command and what it takes
```

A network is edited by bssh, not by hand: `bssh add home NAME DEST` adds a
machine and `bssh remove home NAME` takes one out (both leave the rest of the
file, comments included, as it was). `bssh show home` is the way to read it.
`DEST` is anything ssh takes: `local` is this machine, and two users on one
machine are two members with their own names and `user@host` destinations
(`bssh add home alice alice@box` then `bssh add home bob bob@box`). That is
fine, and show lists both; a line of it can still say one is unreachable, since
each member is checked as its own ssh login. `local` always means this
machine, even when a member is named `local`.

## A shell on another machine

The shell it gives you speaks POSIX sh, the dialect of `dash`: where `dash`
and `bash` differ, expect `dash`'s answer (`command -v a b c`, for one, prints
only the first name found). The README lists the known gaps.

`ssh alpha` becomes a shell on the whole network, not on one machine:

```console
$ bssh home
$ ls /
... alpha beta
$ cd /alpha/tmp        # now you are in alpha's /tmp
```

Inside the shell a bare name runs on the machine holding the current directory,
and `/alpha/...` always means alpha. bssh prints where a command ran when that
was not the machine you are standing on.

To run one command on a machine that is not the first one, `cd` there first
inside the quoted line: `bssh home 'cd /alpha && uptime'` runs `uptime` on
alpha. A `/<name>/...` path at the start of the line works only for a program
path, `bssh home /alpha/bin/uname -s`; a bare name like `bssh alpha uptime`
is refused, and the error names the `cd /alpha && CMD` form.

The same holds inside a loop: each `cd` moves the rest of that line, so
`bssh home 'for m in alpha beta; do (cd /$m && echo "$m $(hostname)"); done'`
prints each machine's own hostname. A bare `$(hostname)` in the loop stays on
the driver for every `$m`; the parentheses keep the loop's working directory
out of the next round. The hostname can differ from the name bssh knows the
machine by (`beta` may answer `beta-box.lan`).

The shell's own line editing, history and completion work (row 5.1). That row
was verified on a one-machine network; on a network with several machines it
has not been tested yet.

`history` lists the shell's own list, the lines typed at the prompt (the same
list Up/Down walk), numbered one per line (`history`, or `history N` for the
last N); `-c` clears, `-d OFFSET` deletes one, `-s WORDS` records a line, `-p`
expands `!N` references, and `-a`/`-n`/`-r`/`-w` append, read new, read all or
write a history file (a name you give, or `$HISTFILE`, which bssh does not
set). A subshell gets its own copy, so `(history -c)` leaves the outer list
alone.

`!` expansion follows bash's: `!N` and `!-N` name a line, `!string` and
`!?string` the last line starting with (or containing) it, `!!` the last line,
and `!^`/`!$`/`!*` its first, last or all words. A word designator may follow
an event (`!10:2`, the range `!10:2-4`, `!:1*`), and a reference can carry
bash's modifiers after `:`: `h` (head, drop the file name), `t` (tail, keep
it), `r` (drop the extension), `e` (keep it), `q` (quote), `x` (split into
quoted words), `s/old/new/` (replace; `&` is the match, `g` every one) and `&`
(the last `s`), chained as in `!$:h:s/a/b/`. A quoted `!` (`'!N'`, `\!N`) is
left alone; a reference that matches no line fails (`history -p` says
`history expansion failed`) and runs nothing.

It is not a record of what bssh has run. Each session starts with an empty
list and nothing is saved when it ends, and a command run by bssh is a script,
which has no history of its own: `bssh home 'history 5'` prints nothing.
`bssh history` is read as a machine named history, not a command (`bssh: no
machine history in home ...`). To see what you typed, be in the interactive
shell: `bssh home`, then `history`. To keep a record across sessions, set
`HISTFILE` and run `history -a` before you leave and `history -r` after you
start. The shell's history is not the place to look for what failed: bssh
keeps a usage log of every run, and `bssh usage --last 10` lists just the 10
most recent runs with their exit codes and first error line, so it finds your
last failing commands after they scrolled by (`bssh usage --since 24h` gives
the day's totals instead, and `--summary` adds those totals to a `--last`
list). Otherwise keep stderr visible, or save it (`bssh home 'make 2>&1 |
tee /tmp/build.log'`).

When the machine you need is down, both lines name it and nothing hangs: `bssh
home 'tail -n 20 /alpha/var/log/syslog'` prints `bssh: tail: alpha is offline`
(exit 1) -- the file is never read, so it is not "no such file" -- and you can
still read the log of the machine you stand on: `bssh home 'tail -n 20
/var/log/syslog'` runs there. A bare `bssh home` shell opens with the same
one-line notice, `bssh: alpha is offline`, and keeps the rest of the network.

`bssh home` with no command is a shell only when its input is a terminal. When
it is not (a pipe, `< file`, `</dev/null`), the input is read as one script and
run, as `sh` reads stdin: `printf 'echo hi\n' | bssh home` prints `hi` and
exits 0, and `bssh home </dev/null` runs an empty script: it exits 0, printing
only the offline-members line if any. Offline members are still named in one
line at the start, and nothing says the shell was not interactive. To run a
script you already have, name it instead (`bssh home deploy.sh`).

## One command

```console
$ bssh home uname -s          # runs the command line, prints Linux, returns its exit status
$ bssh home 'echo hi | wc -c' # a whole shell line in quotes
$ bssh home 'exit 3'; echo $? # 3
```

The command runs on the machine you typed on (the driver), not on the network
as a whole: `bssh home uname -n` prints your own hostname, whichever member
you meant. To work on a member, `cd` there inside the quoted line --
`bssh home 'cd /alpha && uptime'` runs `uptime` on alpha -- since a bare
`bssh home CMD` has no way to name one (see "A shell on another machine"
above, and "there is no `bssh home beta CMD`" under "What is different from
ssh").

A name that is both a network and one of its machines (a network `router`
with a machine `router`) is read as the network: `bssh router ls` opens
router's network and runs `ls` on router -- its output and exit status are
router's. To get a shell there (an interactive one, no command), open it with
`bssh router` and run commands in it (see "A network named like one of its
machines" under "What is different from ssh").

These examples assume `bssh` is on your `PATH`. `tools/install.sh` puts it in
`~/.local/bin` (or `BSSH_INSTALL_DIR`), which most systems add to `PATH`; if
`bssh` is "not found", that directory is missing from `PATH` -- or call bssh by
its full path, `~/.local/bin/bssh`.

That bites when you run bssh from a program with a bare environment, for
example a systemd unit: `env -i PATH=/usr/bin:/bin bssh home ...` fails, because
`/usr/bin:/bin` does not hold bssh. Write the full path --
`env -i PATH=/usr/bin:/bin ~/.local/bin/bssh home ...` -- or keep the install
directory in the PATH you pass: `env -i PATH=$HOME/.local/bin:/usr/bin:/bin
bssh home ...`. Leave it out and `env` says `env: 'bssh': No such file or
directory` (127); under `timeout`, `timeout: failed to run command 'bssh': No
such file or directory` (127): the program never starts. `env -i` also drops
`HOME`: bssh still finds your networks through your account's home directory,
but any tool the command runs sees no HOME either, so pass `HOME=$HOME` unless
you want that. Row 9.3 is the verified case. A task list that spells the
command as `env -i PATH=/usr/bin:/bin bssh ...` is showing the shape, not a
PATH that finds bssh: with bssh installed in `~/.local/bin`, use its full path
there (`~/.local/bin/bssh`) or add that directory to the PATH you pass.

A bare environment changes more than PATH. `env -i` keeps only the variables
you name, and ssh reads others to reach a machine: `HOME` for `~/.ssh/config`,
its keys and known hosts, `SSH_AUTH_SOCK` for a key held by your agent. Two
shells that differ in those (or in `PATH`, which may hold a different `ssh`)
can give different answers for the same network in the same second: `bssh
show home` said `reachable, joined` under
`env -i PATH=$HOME/.local/bin:/usr/bin:/bin HOME=$HOME`, and
`unreachable (refused), joined not checked` in a shell where ssh was refused.
Both are true for the ssh each one ran. Pass the variables
you need -- `env -i PATH=$HOME/.local/bin:/usr/bin:/bin HOME=$HOME
SSH_AUTH_SOCK=$SSH_AUTH_SOCK bssh home ...` -- or compare two shells only when
both reach the network the same way.

What a machine check needs to answer, and what `no answer within 2s` means:
`show` asks each member over ssh for the join check, so it needs what a session
does -- a `PATH` holding your `ssh`, `HOME` for its config, keys and known
hosts, and `SSH_AUTH_SOCK` for an agent-held key. Under `env -i` ssh has none of
these and can spend the whole bound connecting. `unreachable (no answer within
2s)` is that bound, not a verdict on the machine: `show` cuts every check at two
seconds and says this about a member still connecting. It is not ssh's own
`(timed out)`, which is ssh giving up on the connection itself. The check is the
network-wide one described above, with one bound for all members, so `bssh show
home` under `env -i` can print `no answer within 2s` for the machine you typed
on even though that machine answered: another member's connecting spent the
bound. That includes the member that is this machine: its line can say
`unreachable (no answer within 2s)` while `bssh home df /` works, so trust the
command over the listing. The same command in a normal shell, with your ssh and
keys, calls it `reachable`. The listing is a snapshot: to know whether a
member works now, run a command there, `bssh home 'cd /alpha && hostname'`.

`unreachable (<reason>)` in `show` and `offline` in a command are one state in
two words, whatever the reason: `(refused)`, `(timed out)`, `(no answer within
2s)` all mean the machine did not answer, which a command then reports as
`<name> is offline`. "When a machine is asleep" below has the full reading,
including the case where `show` says the machine is reachable but `/<name>`
is a dead mount.

If a line reads unlike this page, check `bssh --version` first: it prints the
commit you run, and the installed program is the newest commit whose CI
passed, so it can be older than the source that words the line better.
`tools/install.sh` updates it.

A service example: `bssh home 'systemctl --user is-active dbus'` prints
`active` (exit 0) when the unit runs, `inactive` or `failed` otherwise. A
plain command runs on the machine you typed on, the driver, so that is your
own user manager; for another member's, stand there first:
`bssh home 'cd /alpha && systemctl --user is-active dbus'` runs it on alpha.

`bssh home COMMAND...` returns the command's exit status like `ssh`. Pipes,
redirects and quotes inside the quoted line are understood by bssh's shell.
Quote the whole line: your shell removes the quotes before bssh sees them, so
`bssh home sh -c "if ..."` reaches bssh as separate words and fails to parse
(the error says so). `bssh home 'sh -c "if ..."'` keeps it whole.

The words after the network are joined with one space and read again as a
shell line, so an argument does not keep its own quoting or spacing:
`bssh home echo a  b` and `bssh home echo 'a  b'` both print `a b`, and an
argument holding a quote, `;`, `*`, `$` or `<` is read as shell syntax --
`bssh home echo "it's"` is an unterminated quote (2), `bssh home echo 'x;y'`
runs `x` and then `y` (127 if there is no `y`). Keep the text inside one
quoted line, where you quote it as you mean it: `bssh home 'echo "it'"'"'s"'`.

A name with a space needs that inner quoting: `bssh home cat /tmp/with space.txt`
reaches bssh as two words (`/tmp/with`, `space.txt`) and `cat` fails on both,
while `bssh home 'cat /tmp/with space.txt'` works -- the space survives only
inside the one quoted line (run on a one-machine network).

Only the first word after the network is a program path: `bssh home /alpha/bin/tool -x f`
runs `/alpha/bin/tool` on alpha with `-x f` as its arguments, but a `/<name>/...` path
later in the line is just a word -- `bssh home echo /alpha/etc/hostname` prints the text
`/alpha/etc/hostname` on home, it does not read alpha's file (verified: `bssh two echo /beta/hostname`
printed `/beta/hostname` with beta offline).

## Which machine has a program

`command -v git` asks the machine you typed on, never the network: a plain
`bssh home 'command -v git'` runs on the driver, and adding `cd /alpha` does
not change it -- `cd` moves the directory, while `command -v` searches the
`PATH` of the shell it runs in, and that is still the driver's. So it can name
a program for a machine that is down, or miss one that is up.

Ask each member by running the program there and keeping its answer:

```console
$ for m in $(bssh show home | sed -n 's/^ *[0-9]*\. \([^ ]*\) .*/\1/p'); do
    bssh home "cd /$m && git --version" >/dev/null 2>&1 && echo "git: $m"
  done
```

Each line is `git: alpha` only for a member where `cd /alpha` worked and `git`
ran; a member that is offline, or not joined, fails on the `cd` and prints
nothing. The same loop for several programs is under "When a machine is
asleep" (the `for p in git tmux
python3` example). To check one member by eye, drop the redirection:
`bssh home 'cd /alpha && tmux -V'` prints tmux's version there, or the `cd`
error that says the member is offline or unjoined.

## A script file

```console
$ bssh home deploy.sh one two
```

The file runs as a script; `$1` and `$2` are `one` and `two` inside it.

Keep the file anywhere you can read it: `~/bssh-test` on a member is
`$HOME/bssh-test` there, and a `/NAME/...` path starts at that machine's
root, so `/alpha/bssh-test` is a directory under alpha's `/`, not alpha's home.
`~` is your home on the machine you typed on (usually `/home/you`), never
`/<machine>` and never a folder named after a machine: a hint's `cd /alpha`
goes to alpha's root, so `mkdir /alpha/bssh-test` may need root while
`mkdir -p ~/bssh-test` does not.

Writing the script with `printf` inside the command is two levels of
quoting, and the inner level is a format string: a `%` reaches `printf` as a
directive, so `printf "date +%F\n"` writes `date +0.000000` (its `%F` is a
float conversion; `%%F` writes `%F`), and `$(...)` in double quotes is run by
your shell on the driver before bssh sees it. Neither is bssh mangling the
text. Prefer a quoted heredoc, where nothing is expanded twice and `%` is
literal:

```console
$ bssh home 'cat > ~/bssh-test/who.sh <<"EOF"
#!/bin/sh
echo "$(hostname) $(date -u +%F)"
EOF
chmod +x ~/bssh-test/who.sh && ~/bssh-test/who.sh'
```

## Copy a file

There is no separate `scp`/`rsync` step: in a session every machine's tree is
already mounted, so ordinary commands copy:

```console
$ bssh home 'cp /alpha/home/me/report.txt /beta/tmp/'
$ bssh home 'cat /alpha/etc/hostname'
```

You can also pipe through a command:

```console
$ cat local.txt | bssh home 'cat > /alpha/tmp/local.txt'
$ bssh home 'cat /alpha/tmp/local.txt' > back.txt
```

To write a command's output into a file on a member, put the whole pipeline
inside the quoted line -- the file is opened by bssh's shell, on the session:

```console
$ bssh home 'date -u | tee /alpha/tmp/x.txt'      # x.txt is written on alpha
$ bssh home 'date -u' > ~/pipe.txt                 # pipe.txt is written here
```

The `>` outside the quotes in the second line is your own shell's, on the
machine you typed on, so it writes a local file whatever member the command
runs on (see below). A `tee` (or a `cat >`) inside the quotes writes at the
member's path. If that member is offline, the write fails at once and names
it, and the status is the pipeline's last command's: `bssh home 'date -u |
tee /beta/tmp/x.txt'` prints `bssh: tee: beta is offline` and exits 1, while
a plain redirect, `bssh home 'date -u > /beta/tmp/x.txt'`, exits 2 with
`bssh: 1: cannot create /beta/tmp/x.txt: beta is offline`. The member's file
is not written either way; run it again when the member is back.

A `>` outside the quotes is your shell's, on the machine you typed on:
`bssh home 'echo hi' > /alpha/x` works only when the network is joined and
alpha's mount is up there, and otherwise fails with a plain OS error that
names no machine (bash: `/alpha/x: No such file or directory`; dash: `cannot
create /alpha/x: Directory nonexistent`; a program's shell may say `failed to
redirect to /alpha/x: ... (os error 2)`). Put the redirect inside the quoted
line, `bssh home 'echo hi > /alpha/x'`, or pipe into bssh (`... | bssh home
'cat > /alpha/x'`): bssh's shell opens the path then, and a failure names the
member (offline: `cannot create /alpha/x: alpha is offline`; not joined yet:
`... alpha is a machine of home, but /alpha is not here`). A redirect to one
of your own files, as in `> back.txt` above, is yours and fine.

One case of that redirect does not fail at all: a `/<name>` that is a plain
leftover directory, not a mount (the member is offline and old files are still
there). Your shell writes into the local directory and exits 0, so `bssh home
'date -u' > /beta/tmp/pipe.txt` writes the file on the machine you typed on
while you believe it went to beta. Check the path is really the member's
mount first (`mountpoint /beta`), and write through bssh instead (`bssh home
'date -u > /beta/tmp/pipe.txt'`), where a failure names the member. A
leftover directory is described under "What is different from ssh".

If a member is offline, a path under it fails at once with `<name> is
offline`. In a pipeline only the last command's exit status survives: `bssh
home '/router/ls 2>/dev/null | head -5'` exits 0 with no output, as if router
had answered, and `bssh home '/router/ls | head -5'` prints the offline line
but still exits 0. The same trap is quoting: in `bssh home "ls /router; echo
$?"` your own shell fills in `$?` before bssh runs, so it prints the status
of whatever you ran last, not of the member's command; single quotes leave it
to the member's shell: `bssh home 'ls /router; echo $?'` gives `1` when router
is offline.
Read the hint, not `$?`: keep stderr (`2>&1`), or put the
member's command where its status is kept (`/router/ls > out 2>&1 || echo
failed`). So a copy to or from an offline member cannot start: use the
member that is up.

On a one-member network there is no `/<name>` before `join` (you are on the
machine already), so copy with ordinary paths, or between it and your own
filesystem. When the missing member returns, start a new session and move
the file across.

`/<own name>` is not `/`, even on the machine you typed on: it is the entry
`join` makes (the view the others get of this machine), so before a join, or
when it is missing, a write under it fails even though `/` is yours:
`printf x > /me/tmp/f` says `cannot create /me/tmp/f: me is offline` while
`printf x > /tmp/f` works (reproduced on a scratch network). For your own
files use ordinary paths (`~`, `/tmp/...`); `/<name>/...` is for standing on
a member.

`~` is expanded by the shell on the machine you typed on, before bssh sees the
path, so that machine's own name cannot stand in for it: on alpha, `/me/...`
is not `~/...`. `sh /me/bssh-test/x.sh` is the shell's own `sh: 0: cannot
open /me/bssh-test/x.sh: No such file` (2) -- after a join `/me` is the link
to `/`, so it reads `/bssh-test/x.sh` instead -- and neither is your home;
`sh ~/bssh-test/x.sh` is. A `/<name>/...` path is
for a file you want read on that member, at its real place in that member's
tree (`/alpha/home/me/bssh-test/x.sh`), not under `~`.

With only this machine answering, do the copy as two ordinary paths on it --
`bssh home "cp ~/a ~/b"` -- rather than through another member's `/<name>`,
which is offline and fails the whole copy (`cp: <name> is offline`).

To copy between two machines, both must answer: the file goes to the other
machine's real path under its `/<name>`, not to `~` (which the shell expanded
here, on the machine you typed on):

```console
$ bssh home 'cp ~/bssh-test/notes.txt /beta/home/me/bssh-test/'
$ bssh home 'sha256sum ~/bssh-test/notes.txt /beta/home/me/bssh-test/notes.txt'
```

Both checksums print the same when the copy arrived; check on the other
machine too, with `bssh home "cat /beta/home/me/bssh-test/notes.txt"`. One
answering machine cannot show a copy between machines: to try it, build a
scratch network with two members (First, once, above) or wait
until the second machine returns. A `cd /beta` that fails with `beta is
offline; /beta is a leftover directory, not beta's mount` means exactly that:
the old directory is still there but nothing is mounted under it.

## Edit a file on another machine

```console
$ bssh home vi /alpha/etc/notes.txt
```

or in a shell session, `cd /alpha/dir` and run your editor there. A full-screen
editor on the driver works (row 8.6); on another member it draws, takes single
keys and returns to the shell in a real terminal (row 8.1).

## A long-running program

```console
$ bssh home 'make -j4'                 # waits, Ctrl-C goes to make, not to bssh
$ bssh home 'sleep 2 && echo done'     # waits for the whole line
$ bssh home 'nohup ./server &'         # starts it and returns
```

To run a long command and a quick one at once, use the shell's own `&` and
`wait` inside the quoted line:

```console
$ bssh home 'sleep 3 & p=$!; echo quick; wait $p; echo long-done'
quick
long-done                            # printed when sleep ends
```

The command returns when the last foreground command finishes, with its exit
status: here `wait $p`, which is the status of `sleep`. `echo quick` is a
second job of its own, so a bare `wait` (no argument) waits for every job and
returns only the last one's status: in `bssh home 'exit 4 & wait; echo $?'`
the line prints `0`, not `4`. Name the job you care about: `wait $p` returns
that job's status, `bssh home 'exit 4 & p=$!; wait $p; echo $?'` prints `4`.
A background job started with plain `&` does not outlive the command line --
it is gone when bssh returns -- so use `nohup ... &` (the line above) to leave
a program running.

A command runs as long as it takes: bssh sets no deadline on the command
itself (the few-second bound described below is only on reaching a machine),
and kills nothing you did not ask it to. Wrap a command you are unsure of in
`timeout N` (`bssh home 'timeout 30 find ...'`) when you want a bound. A command
whose input and output are your terminal gets a real terminal on the machine it
runs on, so Ctrl-C, Ctrl-D and window resizes reach the program. Piped or
redirected commands get no terminal.
Output comes back as the command makes it -- `echo` before a `sleep` shows
at once -- but a command that prints nothing until it is done stays silent:
`find`, `du`, and `sort` (which prints only when its input ends) over a big
tree can take a minute or more with no line at all, on this machine as under
`sh`. That is not a hang. Bound it with `timeout`, or run the part that is
slow off the pipeline: `bssh home 'find ~ -xdev -type f -printf "%s %p\n" | sort -rn | head -5'`
is silent while `find | sort` walks the whole home directory, while
`bssh home 'find ~ -xdev -printf "%s %p\n" | head -5'` answers at once (no
whole-tree sort). Ctrl-C still stops it.

## What is different from ssh

- **The shell runs on the driver.** `bssh home` gives you a shell on the machine
  you typed on; paths are `/<machine>/...` into the other machines' trees. With
  `ssh` the shell itself ran on the far machine.
- **One session, many machines.** `bssh join home` once, then one `bssh home`
  reaches all of them.
- **Paths are real.** `/alpha/home/me/x` is an ordinary path for scripts,
  configs and programs, on every member.
- **The driver is a member too.** `join` gives every machine its own name as
  a symlink to `/`, so on the machine you typed on `/<machine>` is `/` itself:
  `ls /alpha` on alpha lists the root filesystem, not a member's tree. The
  driver's own files are at their ordinary paths (`/home/me/...`); other
  machines' trees are at `/<machine>/...` as always.
- **`/<name>` is a root, not a home.** It is the machine's whole tree from
  `/`, so `~` and `/alpha/home/me` name the same place only if `$HOME` is
  `/home/me` on alpha. `~` is whatever home the shell running the command
  has, never a `/<name>` path: `/alpha/bssh-test` is not `~/bssh-test`; use
  `/alpha/home/me/bssh-test` or just `~/bssh-test`. On the machine you type
  on, `/<own name>` is `/` itself once joined (row 1.5), so `/alpha/tmp`
  there is `/tmp` and `/alpha$HOME` is `$HOME`; before `join` there is no
  `/<name>` at all, even for it.
  An `Input/output error` on a `/<name>` path from an ordinary command
  (`ls -la /` prints `ls: cannot access '/alpha': Input/output error`, with
  no bssh line) is a dead mount left by a crashed session, not a sleeping
  machine: run a command straight on it (`bssh home 'cd /alpha'`) for the
  line that names it and says to unmount, or `fusermount3 -uz /alpha` (see
  "How to read an error" below).
  A `/<name>` that is a plain directory holding old files (no mount, no
  bssh line: `mountpoint /alpha` says it is not a mountpoint) is a leftover
  too, and a plain shell there serves those files as if they were alpha's.
  `bssh show home` names it on alpha's line, and so does a command that
  touches alpha while it is offline (`bssh home 'cd /alpha'`); start a
  session to mount over it. A member that does not answer cannot be mounted
  over, so that line says `alpha does not answer, so it cannot be mounted
  over it; until alpha is up, look at what it holds from a plain shell on the
  driver, outside bssh (ls /alpha: tmp/, x), before deciding anything about
  it` instead of the session fix: the directory still serves old files as
  alpha's, so do not trust them, and do look. Inside bssh you cannot: while
  alpha is offline, `ls /alpha` and `cat /alpha/old/f` fail with a short
  version of that line (the member, and that /alpha is a leftover to look at
  from a plain shell), `cd /alpha` fails with the whole line, and a redirect
  (`echo hi > /alpha/x`) or `exec 3>/alpha/x` with the whole line after dash's
  `cannot create` -- once per write. The line itself names what is there, and
  the look is
  from a plain shell on the driver,
  outside bssh, where /alpha is just the directory. The line does not offer a
  removal: deleting it is your decision after looking, not a command to paste
  from an error. Only your own
  directory is named: `/home` or `/tmp` at a member's name belong to the
  system, and bssh says nothing about them.
- **Nothing stays behind.** When the session ends, every mount and socket is
  gone (row 4.2).
- **A bare name follows your directory.** `tool` runs on the machine holding
  the current directory.
- **There is no `bssh home beta CMD`, and no `bssh home:beta CMD`.** To run on
  another member, stand there: `cd /beta` and run the command, or use
  `/<machine>/...` paths. `NETWORK:MEMBER` is no bssh form (unlike ssh's
  `user@host`): when both halves are real, `bssh home:beta uptime` says
  `home:beta is not a form bssh takes: run on the member with 'bssh home "cd
  /beta && CMD"' (/beta is its whole filesystem)`. Typing a
  member's name as a command is told how to fix it, and the fix is one that
  works: `bssh: "beta": beta is a machine of home, not a command: cd /beta
  runs commands there; write files under $HOME there` when `/beta` is there
  (the line leads with the machine, never `no command`, since a command was
  given). On a
  member that is not joined yet the line says so instead ("/beta is not here:
  run `bssh join home` first, then `cd /beta` runs commands there"), on one
  left out of the session ("left out of this session: it does not answer
  now", also for a member `BSSH_SKIP` left out), and for a light member not
  mounted yet ("not mounted yet: `cd /beta` takes its mount on first use").
  A plain host directory with the member's name is not the member: `/home`
  is the driver's own home, so the line still says `/home is not here` for a
  member named `home`. In a shell, the network's own name (`home ls`, ssh's
  form) is no command either: run `ls`. With a slash but no leading one, the
  word is looked up, not read as a path, so the line says which part is which:
  `home/command` is `bssh: "home/command": no command (home is the network,
  not a member: home/command is no path -- run command, or bssh home command
  to run it there)`, and `home/beta` (a real member) says `beta is a machine
  of home, not a path: cd /beta runs commands there, or bssh home beta`.
  A relative path (`./count.sh`, `sub/x`) is looked up from the shell's
  current directory, which the line names: `./count.sh` says
  `no command (no program at ./count.sh: a path is not a command here --
  it is looked up from /where/you/are: check that directory, or cd
  /<machine> (beta) and run it there)`.
- **A network named like one of its machines.** When the network's name is
  also a member's (a network `router` with a machine `router`), a command like
  `bssh router ls` opens the network and runs the command on `router`, as
  `cd /router && ls` would: its output and its exit status are router's.
  `bssh router 'tail -n 20 /var/log/messages'` reads router's file, and when
  router does not answer you get router's own line -- `router is offline`, or
  `router is mounted but not answering (a dead mount); ...` -- not this
  machine's answer with exit 0. (Until this changed it ran in the driver's
  shell, and the owner read the driver's syslog as router's: #1304.)
  A command that already stands on the member (`bssh router 'cd /router && ...'`,
  `bssh router /router/bin/ls`) runs as typed; only a whole path word counts
  (`/router` or `/router/...`, quoted too), so a mere mention -- `http://router/`,
  `/routerx`, `/router-old` -- still runs on router, not here. `cd /router` alone is not a way
  onto a remote member: it
  exits 2 with `cd: /router: router is offline (it does not answer now, so
  join cannot help yet; bssh show home lists its state)` when router is
  unreachable (and so does `cd /router/tmp`, with its own path quoted); when
  router answers but an earlier session left
  /router mounted and not answering, the line is instead `cd: router is
  mounted but not answering (a dead mount); unmount it: fusermount3 -uz
  /router, or restart bssh`. For a local member `/router` is only the
  directory `join` made, not the
  member's tree (`/router/etc/hostname` is not there), and `cd /router/tmp`
  fails with `can't cd to /router/tmp` unless that directory exists on the
  driver.
  Before `join`, even the driver's own name is missing, and bssh says
  which machine it is: `bssh demo 'cd /alpha'` is `cd: /alpha: No such
  file or directory (alpha is not joined: /alpha is not here, so run `bssh
  join demo` first, then `cd /alpha` runs commands there)` (in a wake the
  hint names the owner's shell instead). A leftover mount there is the
  dead-mount case, not a directory: `ls /router` then fails with an I/O error
  from whatever `ls` you use (a Rust one prints its raw `Os { code: 5, ... }`),
  and `bssh home 'cd /router'` gives the readable line that says to unmount
  it. In a mind's wake (`BSSH_NO_JOIN=1`) that line ends `(this session cannot
  unmount: ask the owner)`: unmounting is the owner's act there, so ask the
  owner instead of running `fusermount3`; in your own shell it is yours to run.
  Opening `bssh router` with no command still gives you the driver's shell,
  not router's. When the member `router` is this machine (`router local` in
  the file), there is nothing to route to: the shell is router's
  own (`/router` is `/` once joined), so `bssh router hostname` prints this
  machine's name -- it is router's answer.

## When a machine is asleep

A member that cannot be reached when the session starts is left out: bssh
opens with the rest. A bare shell names it in one line at the start; a
command or script (`bssh home COMMAND`) names it only when the first thing
touches it (a path under it, or a program on it), once, in the line that
fails: `bssh: cat: <name> is offline` (or `open /<name>/...: <name> is
offline`), never a hang. The file is never looked at: the error names the
machine, not a missing file, so a path under an offline member fails before
anything is read there. `bssh show home` lists which machines answer now. A
command that never mentions it is not told about it. Start a new session
after it returns and it is included again. A machine that drops mid-session
fails in bounded time and works again on return (row 4.3).

Offline, a member's `/<name>` is not listed at all: `ls /beta` and `ls -la
/beta` both say `bssh: ls: beta is offline` (exit 1), not an empty directory.
A write under it fails at once too: a shell redirect, which opens the file
before any command runs, is `bssh home 'echo hi > /beta/x'` -> `bssh: 1:
cannot create /beta/x: beta is offline` (exit 2), while a command that opens
the path itself is named by the command: `touch /beta/x` and `cp
/etc/hostname /beta/x` both print `bssh: touch: beta is offline` (or `cp:`,
exit 1). Either way it says offline, not a generic I/O error, and never
waits. `BSSH_SKIP=beta` gives the same lines, as if it were offline.
When the member answered but its mount never appeared (no FUSE there,
`fusermount3: mount failed: Operation not permitted`, a connection that
dropped), the line keeps the mount's own last words in parentheses:
`bssh: cat: beta is offline (fusermount3: mount failed: Operation not
permitted)`, and a bare shell's opening line says the same. A member that
simply does not answer has no such reason: the bare `<name> is offline`.

A mount left behind (a dead mount) is not a sleeping machine: `<name>` is
mounted but nothing can be read through it, and the command stops with the
dead-mount line in "How to read an error" instead of opening with the rest. It
waits up to half a minute for the check before it says so. The `fusermount3`
line printed works only for a mount of your own, with no root needed; a mount
another user made (a shared machine) needs that user or root to unmount it.
Then run the command again; if the mount stays, the machine it points at or
the session that made it needs restarting. For a light member, mounted on
first use, the mount is checked before the dial: if /<name> is a dead mount
and the member's ssh does not answer either, the line is still the dead-mount
one, not `<name> is offline`, since the mount, not the machine, is what the
path meets. In a mind's wake (`BSSH_NO_JOIN=1`) the line ends by saying the
session cannot unmount and to ask the owner.

The same machine can read differently in the two places, because each checks
on its own: `bssh show home` calls a member that gave no answer `unreachable
(<reason>)` -- `(refused)`, `(timed out)`, `(no answer within 2s)` -- and
leaves its joined question as `joined not checked`, while a command that
touches it says `<name> is offline`. They are one state in two words:
`unreachable` means show's check got no answer, which is what a command then
reports as offline; `joined not checked` means nobody asked, so it is not
said either way. The reason on an `unreachable` line is the member's own
plain command, not the shared check's: the check is the whole network's join
check and returns its first failure, which can be another member's, so its
words would change between runs for the same machine (`(no answer within 2s)`
one run, `(refused)` the next). Usually they agree and you cannot tell; when
they disagree, the member's own answer is the one shown.
A refused key reads `(permission denied, the key was refused; run bssh join
NAME)`, so the fix is on the line.
The check's own words still appear after `joined not checked:` when the
member answered, and there they can name another member: the text starts with
`checking <name>`, the first member asked, and only then gives the error
(`checking me: n80: refused: ...` on n80's line too). An ssh that refuses
the check before it runs -- a policy allowing ssh only in its own
containers -- is said in a person's words, not the shim's:
`checking me: ssh was refused before it ran; run bssh join me there` (the
member was never asked, so its key is not known to be the problem). When
that member does not answer a plain command either, the line is the bare
`joined not checked`: its own line already says why, and a join there would
fail too, so neither the reason nor a join is repeated. A member that did not
answer is also the reason a check's text can be left off another member's
line: the check returns its first failure, and if that names a member that
does not answer, that member's line carries it. A check
that failed for a reason
that is not the connection -- a dead mount, a refused join script -- stays
`reachable` only if the member answered a plain command too, and its line
keeps the check's own
text after `joined not checked:`. "Answered" means a plain command ran on
the member as well: if ssh refused that too, nothing connected whatever the
check's error looked like, and the line is `unreachable (<reason>)` with the
plain command's reason, not `reachable`.
`show` checks every member at once within 2 s, a
command waits up to 4 s when it touches a member for the first time, and a
machine that is slow, busy or drops packets can answer one and not the
other -- so `show` saying `unreachable` while a command under the member
works, or the reverse, is not a contradiction: each line is true for its own
check at its own moment. Run the command to know whether a member works now,
and `show` again for the current listing; a new session after a member
returns includes it again. A `/<name>` left mounted but dead is checked
before the dial, as a session does: `show` prints the dead-mount line
(with the unmount) for that member whatever ssh would say, since reaching
the machine would not clear the mount. If the member answered but the check
failed for another reason, `show` keeps the check's own line instead of
calling the machine unreachable. `show` opens no session,
so `BSSH_SKIP` does not apply to it: a member you skipped is still listed and
still checked (DM #1165: `BSSH_SKIP=router` yet `show home` tried router). The
skip only shapes a session's lines, as above.

**Row 9.1** (offline members, the exact wording above) is `verified` by the
breaker (test of record and attack run pass). Running two sessions at once
(9.2) is `verified` too: both work, and ending one leaves the other's mounts
usable.

When no other member answers (only the machine you typed on is up, or every
other member is offline or light and unreachable), do the task on this
machine: a path with no `/<name>` prefix is the driver's own tree, so
`find /var/tmp -type f -exec du -h {} + | sort -rh | head -n 5` lists the five
biggest files under `/var/tmp` (`find` walks the tree, so it is slow over a
mount; run it on the member holding the directory when it answers). The
members of a network are exactly the ones `bssh show home` lists, joined or
not; a script that runs on every member that answers loops over that list,
and `/<name>` names another member while `/` is the machine you typed on
(row 1.5).

There is no single "run on every machine" command; loop over the members
`bssh show` lists:

```console
$ for m in $(bssh show home | sed -n 's/^ *[0-9]*\. \([^ ]*\) .*/\1/p'); do
    echo "== $m"; bssh home "cd /$m && hostname" || echo "failed on $m"
  done
```

`cd /$m && hostname`, not `/$m/hostname`: `/hostname` is not a program on any
machine, and for the machine you typed on `/<own name>` is `/` itself, so
`/$m/hostname` there is just `/hostname`. `cd` switches to the member first,
so a bare command runs there; an unjoined member fails on the `cd`.

An offline member makes its own command fail (exit 2, `cd: beta is
offline`: `cd` is the shell builtin, and a failed `cd` exits 2) without
stopping the others; `|| echo` keeps the loop going and
marks which one failed. The line says the member is offline, not which
`/<name>` entries are missing or that a join would fix it: `bssh show home`
tells a member that is merely unjoined from one that is down. Do not test a
member with `command -v` (or `[ -x ]` on a bare name): those check this
machine's `PATH`, not the member's, so they report a program for a machine
that is down. `cd` does not change that (`command -v` searches `PATH`, and the
`cd` only moves the directory): after `cd /$m`, `command -v git` still finds
the driver's git, or nothing. Run the program itself after the `cd` and let
its status answer: `bssh home "cd /$m && git --version"`. A bare name runs on
the member holding the directory, and an offline or unjoined member fails on
the `cd`. Run on a two-member network with one member offline.

The `||` above also fires on a member that answered and then failed, so
`failed on $m` alone does not say the machine was down. Check the member
once, then run on it, so a machine that is down is named once instead of
printing the long `cd` line for every program:

```console
$ for m in $(bssh show home | sed -n 's/^ *[0-9]*\. \([^ ]*\) .*/\1/p'); do
    if bssh home "cd /$m && true" >/dev/null 2>&1; then
      for p in git tmux python3; do
        bssh home "cd /$m && ($p --version || $p -V) >/dev/null 2>&1 && echo \"$p: $m\""
      done
    else echo "== $m: no"; fi
  done
```

A member that does not answer is the `== $m: no` line, and a program that is
missing on a member that does answer prints nothing for that pair -- `no` is
never said about a machine that was not checked.

`bssh home` keeps the status of its line's last command: `bssh home 'false'`
is 1, `bssh home 'cd /beta && hostname'` is 2. With `;` instead of `&&` the
`cd` failure is still printed but the status is 0, because `hostname` ran
last (`cd /beta; hostname`), and a trailing `true` hides any failure. Use
`&&` so a failed `cd` skips the rest and its status is kept. The loop keeps
no summary, though: after `done`, `$?` is the last iteration's, so
`echo $?` can print 0 while earlier members failed. Record the failures
yourself:

```console
$ failed=
$ for m in $(bssh show home | sed -n 's/^ *[0-9]*\. \([^ ]*\) .*/\1/p'); do
    bssh home "cd /$m && hostname" || failed="$failed $m"
  done
$ echo "failed:$failed"
```

The loop tries `-V` as well as `--version`, because not every program takes
`--version`: `tmux --version` prints its usage and exits 1, while `tmux -V`
prints the version. A program that takes neither prints nothing for that
pair: check it by hand with `--help`, or run the subcommand you actually
need and read its error.

## How to see state

```console
$ bssh show home       # per machine: reachable or not, joined or not
$ bssh --version       # which build is running (the commit it was made from)
$ bssh usage -last 10  # what you ran lately, and which of it failed
```

Each member's line starts with what it is: `local, this machine is
<host name>` for the machine you are typing on (the network file may give it
another name, `alpha-host`; the host name is what commands there print), `ssh
<destination>` for a member reached over ssh, and `light, ssh ...` or
`light, adb ...` for a read-only one.

Listing the open sessions on a network (pid, since when, terminal) is part of
`bssh show` (row 9.6), verified by the breaker. The last line is `sessions:
none open` when no bssh session runs on that network now, or `sessions: N
open` with one `session PID, since TIME, on TTY` line each. A session is open
while a `bssh NAME` shell, command or script runs; `none open` with a shell
you think you have open usually means it ended, or is on another network. It
reads the sessions recorded in `/tmp` and in `$TMPDIR` when that is another
directory, so a session started under either is listed once.

Every run also appends one line to a private log at
`~/.local/state/bssh/usage.jsonl` (`$XDG_STATE_HOME` or `$BSSH_STATE_DIR`
move it): time, who ran it, network, command words, exit code, duration and
the first error. It is a record for debugging and for steering development,
not something you edit. `bssh usage` summarises it: runs and failures per day,
each error with a count and an example command (the 20 most common; a line
says how many more there are), the slowest commands and who ran them (a
terminal when both input and output are one; otherwise a service when bssh
runs inside a systemd unit or service, which sets `INVOCATION_ID`; otherwise
another program -- so a run from a mind's or a task's shell, itself under a
service, counts as a service; the log's raw `who` field is `tty`, `unit` or
`other`); `bssh usage --since 24h`
keeps only the last day, `--only WHO` keeps one caller (the `who:` words:
`terminal`, `service` or `program`, or the log's own `tty`, `unit` or
`other`; every section is then about those runs, and a word that is no caller
is refused in one sentence), and `--last N` adds the N most recent runs,
newest first, each with its caller, exit code, and for a failed run the first
error the log kept (`--last` alone shows the last 10). The sections always
print in the same order -- the counts, a line per day, `errors:`, `slowest:`,
`who:`, then `last:` -- and `--last` only adds the last list: it does not
hide the others, so on a long log the recent runs are at the end (`bssh
usage --last 50 | sed -n '/^last:/,$p'` starts at them). The page above
`last:` is not yours alone: it counts every run in the span, by every
caller on this account (the `who:` line splits them by kind), so to find
your own runs narrow it: `--only` keeps one
caller kind, `--since` one time span, and the `last:` list (with `--last`)
is already newest first. There is no per-person filter: `who` is the kind of
caller, not a name, so narrow by kind and time, or read the log itself
(`jq -c 'select(.who == "tty")' ~/.local/state/bssh/usage.jsonl` keeps the
runs made at a terminal). `slowest:` is the 5 slowest runs of the whole
span, not of the `last:` list, and its header
says how many runs it chose from (`slowest: (of 45623 runs)`); each row is
the duration, the start time, the caller, the exit code and the command, so
a 28-hour row reads as the one session that sat open, not as a hung command
(`102065663 ms  2026-12-10T05:40Z  terminal rc 129  home`). `--since`,
`--only` and `--last` together cover the same span: `--last` lists only runs
`--since` and `--only` kept. A long command is cut to its last 60
characters, marked
with a leading `…`, so its end -- the script or argument that failed -- stays
readable. Its start, the network and the command name, is the first thing
lost: two long commands that differ only there read the same, and the full
line is in the log. An empty or missing log says so in one line; a span with
no runs inside a log that has runs says how many the log holds and their
oldest and newest time, so a `--since` that is too short is not mistaken for
an empty log. `-last` with one dash is the same flag (`bssh usage -last 10`
works too, and a bare `-last` shows the last 10 like `--last`): bssh's flags
read either way, and `--last --since 24h` means
both. A count that is no number (`--last abc`, `--last -1`, `--last -x`) is
refused in one sentence, `usage: --last wants a count, not "abc": bssh usage
--last N` (exit 1), not the flag package's dump; a bad `--since` gets
`usage: --since wants a duration, not "abc": bssh usage --since 24h`, and a
negative one (`--since -24h`) the same sentence: it would keep no run.
Control characters in a log field (an escape sequence in a member's error
text, say) are dropped, never sent to the terminal, so a row cannot clear
your screen or set its title.
An unknown flag is named with the three bssh usage takes: `usage: no flag
--fail: bssh usage takes --since DURATION, --last COUNT and --only WHO (bssh
usage --help lists them)`, and `bssh usage --help` prints those three, one
line each, in bssh's own style rather than the flag package's dump.
There is no flag to show only failed runs: the `last:` lines carry the exit
code (`rc N`), so narrow with an ordinary filter. `bssh usage --last 50 |
grep -v 'rc 0'` keeps the failures. The log itself is one JSON object per run
(`ts`, `who`, `net`,
`cmd`, `rc`, `ms`, `err`), so `jq -c 'select(.rc != 0)' ~/.local/state/bssh/usage.jsonl`
lists every failed run with its error, and `select(.who == "NAME")` keeps one
caller's runs.

How big a file is, and which is biggest, is an ordinary command, not a bssh
feature. `ls -S DIR | head` lists the biggest names in one directory
(directories included). Under a whole tree, `find DIR -type f -exec du -h {} +
| sort -rh | head` lists the biggest files: plain `du -ah DIR | sort -rh` leads
with the directories, since a directory totals its contents. Sizes are rounded
to 4K blocks (`du -b` for bytes), the walk is slow over a mount (run it on the
member holding the directory), and `find`/`du` write unreadable directories to
stderr while the exit status is `head`'s 0, so errors do not stop the listing.
A path with no `/<name>` prefix is the machine you typed on.

These commands print nothing until the walk ends: `find`, `du` and the `sort`
after them have no progress line, and a big tree (a whole `/var/tmp`, a home
directory) can take minutes with only a blinking cursor, on this machine as
over a mount. bssh passes their output through as it comes, so the silence is
the commands', not a hang. For one directory `ls -lS DIR | head -6` answers at
once; for a tree, bound the walk (`timeout 20 du -xh --max-depth=1 DIR`) or
start it from the directory you care about, and press Ctrl-C if you only
wanted a name.

## How to read an error

Not everything bssh prints is an error. When a command first touches a member
that is not mounted yet, bssh prints a progress line on stderr and goes on:
`mounting <host>:/ at /<name>` for a member over ssh, `mounting this machine
at /<name> on <machine>` (or `... (nfs)` on a macOS member) for the view the
others get of the machine you typed on, and `mounting <name> at /<name>
(light, read-only)` for a light member. They mean the mount is there, not
that something is wrong. A mount is announced only once it appeared: a member
whose mount fails (for example `fuse: bad mount point`) gets no `mounting`
line, and is treated as offline -- a path under it says `<name> is offline`
instead of showing an empty directory, once: a command that never touches the
member is not told about it at all (#1003). When the mount process left a
reason in its log, the line carries it: `<name> is offline (fusermount3:
mount failed: Operation not permitted)`, so a local mount failure is not
read as a sleeping machine. A mount that
will never appear is not waited out in full: once
the mount process has ended (no FUSE, a member that dropped right after it
answered), the 10 s wait stops there. A command that never touches a member
prints none. In the usage log they are not counted as the run's error. The
line for a member over ssh is printed in a bare environment too (a service,
`env -i`): `mounting me@alpha:/ at /alpha` names the ssh destination from the
network file (here `me@alpha`) and the mount point `/<name>` -- nothing more,
and it is not an error by itself; a quick mount prints nothing after it.

- `bssh: no network nosuch; known networks: home, router` - the name is not a
  network in the config directory; `bssh networks` lists the known ones. With
  no network at all the line ends `; create one with bssh new NAME` instead of
  the list. When the name is a machine of a network, the line is that reading
  and nothing else: `alpha is a member of home, not a network: run on it with 'bssh home "cd /alpha && CMD"' (/alpha is its whole filesystem)`.
  That command runs on the driver with the member's path, which reaches alpha
  when the first word is a real program path on it
  (`/alpha/usr/bin/hostname`), not a shell builtin or a bare command name:
  `/alpha/ls` is `/ls`, and `bssh home "/alpha/ls"` fails with `no command`.
  For anything else, stand on the member: `bssh home 'cd /alpha && ls'`.
  When alpha does not answer, that command says so at the `cd`: `cd: /alpha:
  alpha is offline (it does not answer now, so join cannot help yet; bssh show
  home lists its state)` (or `cd: /alpha: alpha is mounted but not answering (a
  dead mount); ...`), and then nothing under /alpha can be read -- the hint is
  the shape to use, not a promise the machine answers now.
  `bssh home CMD` alone runs on the driver itself. A `/<member>/...` path in
  the network slot gets the same line with the path kept: `/router/uptime
  (router is a member of home, not a network: run 'bssh home
  /router/uptime')`. The list names networks, not machines, and `bssh show
  home` lists home's machines. A run that opens a network (`bssh NETWORK ...`)
  also says what `bssh show` would say about that member right now, in place
  of the suggestion when it does not answer: `beta is a member of home, not a
  network: unreachable (refused); once it answers, run on it with 'bssh home
  "cd /beta && CMD"' (/beta is its whole filesystem)`, so an offline machine
  is not read as "no such machine" and the suggested command is not typed
  into a failure. A member that answers keeps the plain hint, with no state
  word. `bssh join` keeps the plain hint, since it checks the members itself.
  `bssh remove` and `bssh add` take the network first, and `remove` shows it
  when the two are the wrong way round: `bssh remove me2 demo` says `no network
  me2 (did you mean 'bssh remove demo me2'? usage: bssh remove NAME MEMBER);
  known networks: demo`. The hint appears only when the second word names a
  network, so a genuinely wrong network name gets no false guess.
- `bssh: no machine nosuchmachine in home (home has alpha, beta; bssh show home lists them)`
  - a bare name that is no network is read as a machine you meant to run on
  (`bssh MACHINE CMD`), so the line leads with that reading rather than "no
  network" (home exists; only the machine was wrong). It says no machine is
  named so -- bssh cannot know a machine that is in no network file -- and
  lists the machines of the first network (home sorts first), with `bssh show
  home` to see them all. With more than one network the others follow as
  `; other networks: lab` -- networks to open by name, not machines. A
  network named after a member of the first one is left out of that list
  (the owner's `router` is a machine of home and also has a `router.net`),
  since it is not somewhere the machine could be. A name
  that is both a network and a member of another is not this case: `bssh
  router` opens router's network, so a bare command there runs on the member
  `router`.
  A word one typo from a command leads with that command: `bssh shwo home`
  says `bssh: did you mean 'bssh show'? no machine shwo in home (home has
  alpha; bssh show home lists them)` -- a mistyped command is not a wrong
  machine name. A swapped pair of letters counts as one typo.
- `<name> is not joined yet (... missing); run bssh join <name>` - run that.
  In a mind's wake (`BSSH_NO_JOIN=1`) the line says instead that join is the
  owner's act there, and `bssh show` lists each member as `not joined` with
  the missing entries, so show and the commands agree. On this machine a
  member is also `not joined: /<name> missing, but commands that stay off
  /<name> run` when the `/<own name>` link `join` makes is absent: commands
  that stay off `/<name>` run, while `cd /<name>` and any path under it fail.
  A member that does not answer is named "offline" instead, with no join hint
  (`cd /beta: beta is offline (it does not answer now, so join cannot help
  yet; bssh show home lists its state)`, not `... run bssh join ...`): join
  cannot help a machine that is not there, so check that it answers first
  (`bssh show NAME`). Both lines start with the state, so `cd /<name>` tells a
  sleeping machine from an un-joined one: `cd /alpha: No such file or
  directory (alpha is not joined: /alpha is not here, so run bssh join home
  first, ...)`.
- `home: /alpha already exists on alpha and is a directory that is not the / link a join makes; a join cannot use it. Rename the member in home.net, or empty that directory and run bssh join home again`
  - join stops before creating anything. The `/<name>` is taken, usually by
  the member's own home directory (a machine named after its user: `/me` is
  `$HOME` on me), so "remove it" would mean deleting a home. Pick another
  machine name in the network file (`bssh remove home alpha`, then `bssh add
  home NAME user@host`), or, if the directory is not a home, empty it and join
  again. `bssh show home` names what each member has.
- `/<name> is mounted on this machine (...); unmount it first, then run bssh join again`
  or `/<name> is mounted but not answering (a dead mount); ...` - a session
  that crashed or lost its machine left its mount behind. Run `fusermount3 -uz
  /<name>` (no root needed for a mount of your own; `sudo umount -l /<name>`
  where fusermount3 is absent, or when the mount was made by another user),
  then run the command again; a join cannot help while the path is taken.
  In a mind's wake (`BSSH_NO_JOIN=1`) the line ends `(this session cannot
  unmount: ask the owner)` instead: unmounting is the owner's act there, as
  `join` is. An ordinary user in their own shell can run the line as printed;
  the owner's shell is the one place to run it from a wake.
- `sshfs is not installed; install it (Debian/Ubuntu: sudo apt install sshfs,
  macOS: brew install macfuse sshfs)` - install it on the machine you type on.
- `bssh: "nope": no command (no such command "nope", and no such machine
  "nope", on home: check the spelling, or cd /<machine> and run it there;
  bssh show home lists the machines)` (exit 127) - the
  bare name is not a command on the network and not a machine name. The
  machine list does not help find a
  program: fix the spelling, or stand on the machine (`cd /<name>`) and run it
  there. bssh words a missing program `no command` (a plain `sh` says `not
  found`); the two mean the same thing.
  A machine left out of the session (offline, or skipped) was not searched, so
  the line names it and says it was not checked, then the next steps:
  `(no such command "nope", and no such machine "nope", on home: beta was not
  checked (it does not answer); check the spelling, or cd /<machine> and run it
  there; bssh show home lists the machines)`. With more than one left out they
  read as a list (`alpha, beta were not checked (they do not answer)`), not as
  one machine that was checked.
  With every machine left out, `cd /<machine>` cannot help, so the line names
  what does instead: `... check the spelling, or run it again once a machine
  answers`. A member skipped by `BSSH_SKIP` is marked `(skipped)` and the
  reason is the skip, not a dead machine: `... not checked (they were skipped);
  check the spelling, or unset BSSH_SKIP and run it again` (one skipped, one
  dead: `the skipped ones are skipped, the rest do not answer`). `BSSH_SKIP`
  comes from the program that started bssh, not from bssh: if a name is
  skipped and you did not set it, the shell or service around you did, and
  `env -u BSSH_SKIP bssh ...` runs without it.
  A name one small edit (a dropped, added or wrong letter; two in a name of
  six letters or more) away from a machine's is named as the typo, with what that
  machine is: `bssh: "alpa": no command (alpa is no machine of home: did
  you mean alpha? alpha is a machine of home, not a command: `cd
  /alpha` runs commands there; write files under $HOME there)`.
- `bssh: "PROGRAM": no command (PROGRAM is a placeholder, not a program: type
  the program's name, e.g. bssh home 'ls -L ...')` (exit 127) - the word is
  the placeholder bssh's own hint prints (`bssh home 'PROGRAM WORD ...'`),
  typed literally. A word in capitals is read as that placeholder, not looked
  up as a machine or a program, so `PROGRAM is no machine` is not said: put a
  real program there.
- `bssh: ls: /me: No such file or directory (me is not joined: /me is not
  here, so run `bssh join demo2` first, then `cd /me` runs commands there)`
  (1) - a program was given a path under a member that has not been joined on
  this machine, so `/<name>` does not exist yet. The same join line follows
  `cd /<name>`, and a member's own name as a command says the same machine
  line (`bssh: "beta": beta is a machine of demo, but /beta is not here:
  ...`), with no `no command` in front of it; in a
  mind's wake it names the owner's act instead of `bssh join`.
- `bssh: "path": Permission denied` (exit 126) - the file exists but cannot be
  run: a directory, or a file without the execute bit. A missing name is
  `no command` with 127 instead.
- `bssh: "/nope/bin/ls": no command (nope is not a machine of home: it has
  alpha, beta; bssh show home lists them, and /nope/bin/ls does not exist)` -
  the path names a machine the network does not have (a typo, or a machine
  missing from its file); the line says which machines there are, and that the
  path itself is missing too. A program word under the name is that same line
  with any argument left unnamed: `/nope/count.sh /nope/five.txt` is
  `bssh: "/nope/count.sh": no command (nope is not a machine of home: ...,
  and /nope/count.sh does not exist)` (127), never the argument's file error.
  A plain path under the name says the same without the program word,
  leading with the ordinary error for the path:
  `cat /nope/etc/hostname` is `bssh: cat: /nope/etc/hostname: No such file or
  directory (nope is not a machine of home: it has alpha, beta; bssh show
  home lists them)` (1), and `echo x > /nope/x` is `bssh: 1:
  cannot create /nope/x: nope is not a machine of home: it has alpha, beta;
  bssh show home lists them` (2), the redirect's own prefix with the same
  list. The command does
  not run; `cd /nope/x` says the same after `cd:` (2): `cd: /nope/x: No such
  file or directory (nope is not a machine of home: it has alpha, beta; bssh
  show home lists them)` -- the ordinary error first, as any shell words it,
  then the machine list. Both facts are kept on purpose: a person who
  mistyped only the file path (`/nope/nofile.txt` for a real directory) must
  hear that the file is missing, not only that some machine name is wrong.
  `test -e /nope/x` is false, `ls /nope/` and globs see no
  such directory, and `cd /nope` alone is an ordinary path when /nope is a
  directory somewhere (a real top-level one like /tmp, or on a local member):
  `can't cd to /nope` (2). When it is no directory anywhere it names the
  machines instead, as a machine name that does not exist: `cd /nope` is
  `cd: /nope: No such file or directory (nope is not a machine of home: it
  has alpha, beta; bssh show home lists them)`. A small edit off a member's
  name gets `did you mean` as before: `cd /alpa` is `cd: /alpa: No such
  file or directory (alpa is not a machine of home: did you mean alpha?
  ...)`. `test -d /nope` still answers false, and a program's own argument
  (`cat /nope`) keeps its ordinary line: only `cd` and `test` place a bare
  name as a directory. A program's *program text* is not a path either:
  `awk /nope/ file`, `sed -n /nope/p file` and `grep /nope/x file` run as
  they do locally, with the member hint only on their file operands. A
  pattern file is the exception: `-f FILE`/`--file FILE` (also `-fFILE`,
  `--file=FILE`) is a file the program opens for its text, so
  `grep -f /nope/x file` is checked as a path. Nor is
  an operand the program never opens: `ln -s /nope/x LINK` makes the link,
  dangling (`/nope/x` need not exist, and `-s` may be clustered or
  `--symbolic`), while a hard link `ln /nope/x LINK` still opens its source
  and is checked like any program's path. A shell is the same: after `sh -c
  CMD` the next word is `$0` and the rest are `$1`, ... (`sh -s` reads stdin,
  the words are the same parameters), so `sh -c 'echo hi' /nope/x.sh` prints
  `hi`; a script word (`sh /nope/x.sh`) is the shell's to open, and fails
  with the shell's line and status 2. A real
  directory of that name in `/` (or on a local member) is an ordinary path.
  When the name is a small edit off a member's, the line says so first:
  `cd /alpa/x` is `cd: /alpa/x: No such file or directory (alpa is not a
  machine of home: did you mean alpha? it has alpha, beta; bssh show home
  lists them)`.
- `bssh: "/alpha/hostname": no command (/alpha is / on alpha, so this is
  /hostname, not a program: for a command, cd /alpha and run it, or type its
  real path)` - the path is under the machine you typed on, whose
  `/<own name>` is a link to `/` once joined: `/alpha/hostname` really is
  `/hostname`, and no program lives there. `cd /alpha && hostname` (or
  `/usr/bin/hostname`) is what you meant. When the first element after
  `/<own name>` is a shell builtin, the line says to run it by itself: for
  `/alpha/command/x` (which is `/command/x` on alpha), `command is the
  shell's own command, so run it by itself (command ...), not by its path`.
  On a network not joined yet the
  `bssh: "/alpha/hostname": no command (no program at /alpha/hostname: a path
  is not a command here -- cd /<machine> (alpha, beta) and run it there, or
  run the program by a path under the machine that has it)`.
- `bssh: "/nosuchprogram": no command (no program at /nosuchprogram: a path is
  not a command here -- drop the leading slash to run nosuchprogram, or cd
  /<machine> (alpha, beta) and run it there)` - a leading slash makes the word
  a path on the machine you typed on, not a command; if you meant the command,
  type it without the slash, and to run a program of another machine, `cd
  /<machine>` first. The list leaves out members that are offline.
- `bssh: "-c": no command (quote the command line: bssh home 'sh -c "..."'; bssh's own flags come before the network, e.g. bssh --help, bssh --version)` - bssh takes no flags after the network (no `-c`, `-h` or `--version` like ssh); quote the whole line instead, and put bssh's own flags before the network word. A `--` after the network is fine and is dropped, as ssh does.
- `bssh: "-L": no command (-L is not a command: bssh has no port forwarding, and -L is ssh's flag, not a shell's; bssh's own flags come before the network, e.g. bssh --help, bssh --version)` - after the network, `-L` (and `-R`, `-D`) is ssh's port forwarding, which bssh does not do: quoting the line would not make it work, so the line says so instead of naming a form.
- `bssh: no network -L (-L is not a network: bssh has no port forwarding, and -L is ssh's flag, not a shell's; bssh takes a network name first, and its own flags come before it: bssh --help); ...` - `-L` (and `-R`, `-D`) is ssh's port forwarding, which bssh does not do, so the line says that instead of suggesting a shell command. Any other dash word in the network slot names the form that runs: `bssh NETWORK 'PROGRAM WORD ...'` (for `-c`, `bssh NETWORK 'sh -c "..."'`), since after the network the words are the shell's line.
- `bssh: no network --; known networks: ...` - the leading `--` was read as a network name. It is now dropped, as ssh does, so `bssh -- home` is `bssh home`; a build older than that fix says this. A `--` after the network is dropped too (`bssh home -- uname -s`), but a command's own arguments keep it: `bssh show -- demo` is two arguments, and show names the dash-leading one (`no flag --`).
- `bssh: add: "bad/name" is not a machine name: use letters, digits, '.', '_' or '-'`
  - machine names cannot contain `/`.
- `bssh: show: no flag -c (show takes only an optional NETWORK; bssh help lists the commands, and bssh usage --help its flags)` - show reads at most one network and takes no flags: `bssh show -c foo` is ssh's `-c` habit, not a machine. With two plain networks it still says `show: want at most one network, got 2 arguments`.
- `bssh: new: want exactly one network name, got 2 arguments (new takes only NAME: did you mean 'bssh new alpha' then 'bssh add alpha beta.example SSH-DESTINATION'?)` - `new` makes an empty network, so a second word is refused: the line spells out the two commands, create the network and then add the member. Three or more words keep the plain count (`got 3 arguments`).
- `bssh: new: demo already exists (/home/me/.config/bssh/demo.net); pick another name, or edit it with bssh add demo MEMBER SSH-DESTINATION / bssh remove demo MEMBER, or delete the file`
  - the network file is already there, so `new` made nothing. The path in the
  line (elsewhere under `$BSSH_CONFIG_DIR`) is the file `bssh networks` lists
  and `bssh show demo` reads (a network just made is empty, so show prints
  `bssh: <path>: no machines` and exits 1, like a command that has nothing to
  run; the `bssh:` prefix is the file's error line, not a broken network).
  Pick another name, extend it with `bssh add`, take machines out with
  `bssh remove`, or delete the file.
- `bssh: add: "me" is a member of demo, not an SSH destination: to reach the machine me already names, use its destination (local), or write `other local` for this machine`
  - the destination is a member's name, not a host. `bssh add demo other me`
  would make `other` reach ssh at the host `me`, while `me` already means this
  machine, so `bssh show demo` would list two members for one machine and call
  one of them unreachable. The line names the existing member's real
  destination and the command for a second name for this machine; a host that
  happens to share a member's name is written as an SSH destination
  (`user@me` or `me.example`).
- `bssh: join changes a network or a machine and is not allowed from a mind's wake (BSSH_NO_JOIN=1); ask the owner to run bssh join`
  (exit 2; `new`, `add` and `remove` say the same with their own name) - this
  shell is an automated wake, not the owner's, and the command would touch the
  owner's real network or a machine. With `BSSH_CONFIG_DIR` pointing at a
  scratch directory, `new`, `add` and `remove` are allowed (a scratch
  directory or network file that is a symlink into the owner's config
  directory is not scratch); ask the owner to run `join`.
- `bssh: <path>: no machines` (exit 1) - the network file exists but lists no
  machine, so there is nothing to show or run: `bssh show demo` and
  `bssh demo ls` both print it until one is added (`bssh add demo NAME DEST`,
  or edit the file). `bssh networks` still lists the network, and show reads
  it normally once it has one.
- `cat: /alpha/nosuch: No such file or directory` - the shell's own line: the
  path on a real machine does not exist. `ls /alpha/` shows what the machine
  has. bssh does not rewrite it, so it names the path but not the fix: check
  the spelling against `ls DIR`, and that DIR is the one you meant
  (`pwd` on that machine, `cd /alpha && pwd`). A path with no `/<name>`
  prefix is a plain local path and gets the same line
  (`cat: /nonexistent-file-xyz: No such file or directory`, exit 1) - no
  machine is involved, so `bssh show home` cannot help.
- `bssh: BSSH_SKIP names note3, which is not a machine of home: it is
  skipped; bssh show home lists them, and unset BSSH_SKIP (env -u BSSH_SKIP)
  to stop skipping` - a notice, not an error: `BSSH_SKIP`
  (set by the program that started bssh, not by you) names a member this
  network does not have, so it is skipped on every run, and the line comes
  once per run, successful or not. The same line without `bssh:` is printed by
  `bssh join`. It is printed by commands that use a network, not by `bssh
  show` or `bssh networks`. The name in it is a leftover from another
  network: check it against `bssh show home`; the command's own error, if
  any, is the one worth reading. The line comes from the environment, not
  from bssh's own config: `env -u BSSH_SKIP bssh home ...` runs without it,
  and an empty value (`BSSH_SKIP=`) skips nothing, so it prints no line.
  If you build a scratch network, unset it first (`unset BSSH_SKIP`): a name
  left over from your home network is reported on every command, so a fresh
  demo network seems broken when it is not.
- `bssh: <command>: running on <name>` - a notice, not an error: the command
  ran on a machine other than the one holding your directory (rules 2-4).
  A successful run may end with it; a failed one has its real error after it.
- `bssh: cannot cd to <dir> on <name>` - the command did not run: your
  directory does not exist on that machine. This happens when the machine
  has no view of this machine's filesystem (the reverse mount is missing or
  failed), so a path here has no meaning there. It is not the "running on"
  notice: that one is printed only after the command really started, on the
  machine it names. The command's own run finds the directory when it is
  under the machine's tree (`cd /<name>/...`); otherwise `cd /<name>` first
  and run from a directory the machine has.
  `<dir>` is your directory as that machine sees it: this machine appears
  there as `/<driver>` (its first name in the network file), so standing in
  `/tmp` here and running on `beta` says `cannot cd to /alpha/tmp on beta`
  when `alpha` is the driver. When it differs from your directory, the line
  adds it: `(your directory /tmp, which beta sees there)`. What is there is
  this machine's whole filesystem, except the `/<machine>` entries bssh
  mounts there: every member's name is left out, so a member never sees
  itself through this machine, and `/tmp` is there too when the reverse
  mount is up. A link is followed before that check, so a link into one of
  those trees (or a file made through such a link) reads as not found, not
  as the other machine's file.

## In progress

The acceptance table is the source of truth. As of this page: tmux inside an
ssh login (9.4), showing open sessions (9.6), the installed program's CI
provenance (9.7), `bssh usage` (11.3), the plant reading the usage log (11.4)
and retiring the old terminal-window scraping (11.5) are `verified`. Light
members work for the cases that are tested: a light ssh member without sftp
or `stat` (10.2), an `adb:` phone (10.3), `BSSH_SKIP` (10.4), giving up on a
stalled one within 30 s (10.5), mounting only on first access (10.8), a
listing that costs one round trip per directory (10.9) and a member that does
not answer left out like an offline one (10.10) are all `verified`. The
owner's week of real use (9.8) is `owner`. A real macOS member (6.1), editing
there (8.8) and the owner's real router and phones (10.6, 10.7) wait on the
owner's hardware.

## Light members: router and phone

A light member is a router or a phone that needs nothing installed on it and
is read-only: its files appear under `/<name>`, written in the network file as
`NAME DEST light` or `NAME adb:SERIAL` (see
[design.md](design.md#light-members)). `bssh show` marks it light and says
whether it answers; `bssh join` creates nothing on it.

What is tested: `ls`, `cat`, `find` and a copy out of `/<name>/...` work, a
write fails with a read-only error, and a program under it runs there - for a
light ssh member without sftp or `stat` (10.2, verified) and for a phone over
`adb:` (10.3) - and `BSSH_SKIP=name,name` leaves members out of a session and
out of join, naming a skipped member only when a session touches it (or at
the start of a bare shell), like an offline member, and reporting a name that
is not in the network (10.4, verified). A member that stalls gives up within 30 s with a
clear error, without hanging the session or the other members (10.5, verified).

A bare name in a directory under a light member runs there even when `PATH`
has no entry under `/<name>`: the member's own `PATH` decides, and a `PATH`
entry under your `/<name>` mount (`/<name>/bin`) is searched as the member's
own path (`/bin`), because the member has no `/<name>` directory.

The owner's real router and phones (10.6, 10.7) wait on the owner's hardware.
