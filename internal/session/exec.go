package session

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/genaforvena/bssh/internal/netfile"
	"mvdan.cc/sh/v3/expand"
	"mvdan.cc/sh/v3/interp"
)

// member is one machine of the network as the shell reaches it: its mount
// point /<name> on this machine, and the way to run a command there.
type member struct {
	name  string
	point string
	host  string // SSH destination; empty for the machine bssh runs on
	adb   string // adb serial; set instead of host for a phone
	light bool   // never joined, mounted read-only
}

func (m member) local() bool { return m.host == "" }

// members lists the network in lookup order.
func (s *session) members() []member {
	out := make([]member, 0, len(s.net.Machines))
	for _, m := range s.net.Machines {
		mb := member{name: m.Name, point: "/" + m.Name, host: m.Host, adb: m.ADB, light: m.Light()}
		if m.Local() {
			// The file's word for this machine ("local", or its own
			// hostname) is never an SSH destination: nothing about this
			// machine is reached over the network.
			mb.host = ""
		}
		out = append(out, mb)
	}
	return out
}

// memberAt returns the machine whose mount point is a prefix of path, if any.
// Mount points can nest: this machine's own name (/alpha) is a directory
// inside another member's tree, since the driver serves / there, so
// /alpha/x is under both /beta and /alpha by prefix. The longest point
// wins: the path is under the inner mount, and a cd there on the outer
// member fails (#525).
func (s *session) memberAt(path string) (member, bool) {
	var best member
	for _, m := range s.members() {
		if path != m.point && !strings.HasPrefix(path, m.point+"/") {
			continue
		}
		if best.name == "" || len(m.point) > len(best.point) {
			best = m
		}
	}
	return best, best.name != ""
}

// execHandler runs a simple command on the machine it belongs to: a program
// under /<machine>/ runs there, and a bare name runs there when /<machine> is
// on its PATH. Otherwise it runs here, as mvdan's default handler does. When
// that machine is not the one holding the shell's directory, it says which
// machine ran it (design rule 4).
func (s *session) execHandler(next interp.ExecHandlerFunc) interp.ExecHandlerFunc {
	return func(ctx context.Context, args []string) error {
		hc := interp.HandlerCtx(ctx)
		// A program or argument under a member left out of this session
		// fails at once, naming the member instead of the path; one under a
		// name that is no machine of the network names the typo instead.
		if hint := s.offlineHint(append([]string{args[0]}, operandArgs(args)...)...); hint != "" {
			fmt.Fprintf(hc.Stderr, "bssh: %s: %s\n", args[0], hint)
			return interp.ExitStatus(1)
		}
		if hint := s.unknownHint(args); hint != "" {
			fmt.Fprintf(hc.Stderr, "bssh: %s: %s\n", args[0], hint)
			return interp.ExitStatus(1)
		}
		// An argument under a member whose /<name> is not here (join has not
		// run): the program would say only "No such file or directory" for a
		// path the `no command` hint promises works after join (#1039). The
		// program word itself is left to its own `no command` line.
		//
		// Only a program that opens its arguments gets this: dirname and
		// basename merely read the string, and would otherwise fail on
		// /alpha/x where they print /alpha (#1045).
		if opensArgs(args[0]) {
			for _, a := range operandArgs(args) {
				if nh := s.notHereMember(a); nh != nil {
					fmt.Fprintf(hc.Stderr, "bssh: %s: %v\n", args[0], nh.PathReason())
					return interp.ExitStatus(1)
				}
			}
		}
		// A light member's mount is taken on first access (row 10.8): a
		// program named with a path under it is that access, since the
		// program opens the path itself, not through the shell. A builtin
		// opens nothing, and a bare name is looked up on the member itself
		// by commandMachine, so neither needs a mount.
		if !isBuiltin(args[0]) {
			for _, a := range args {
				if err := s.lazyAt(a); err != nil {
					var off offlineError
					if errors.As(err, &off) {
						fmt.Fprintf(hc.Stderr, "bssh: %s: %s\n", args[0], off.Error())
					} else {
						// A dead mount is not the member's state but the
						// path's: the program never ran, so the line names
						// it, as the offline one does (`bssh: tail: ...`),
						// instead of standing bare (#1348).
						fmt.Fprintf(hc.Stderr, "bssh: %s: %v\n", args[0], err)
					}
					return interp.ExitStatus(1)
				}
			}
		}
		m, ok := s.commandMachine(hc.Dir, hc.Env, args[0])
		if ok {
			if !m.local() {
				// A shell builtin (echo, cd, pwd, ...) is not a program on m,
				// so it runs here, in the shell, as it does on the driver.
				if isBuiltin(args[0]) {
					return next(ctx, args)
				}
				return s.runOn(ctx, hc, m, args)
			}
			// A command from another machine's tree still ran here (this
			// machine is the driver, so there is no ssh hop), and row 3.4
			// asks for that to be said: the notice is the same one runOn
			// prints after its cd.
			if here := s.currentMachine(hc.Dir); here.name != m.name {
				fmt.Fprintf(hc.Stderr, "bssh: %s: running on %s\n", args[0], m.name)
			}
		}
		// Running here: no member holds the program, or the member holding
		// it is this machine. Every machine's filesystem is here at /<name>,
		// so the binary the shell would run is the one in this machine's
		// PATH; when there is none, name it as a plain shell would. The
		// default handler would say instead a raw `stat PATH: no such file
		// or directory`, which reads as a missing file, not a program (#854).
		if !isBuiltin(args[0]) {
			// LookPathDir, not exec.LookPath: a relative PATH entry and a
			// name with a slash resolve against the shell's directory, not
			// the process's (#860).
			if _, err := interp.LookPathDir(hc.Dir, hc.Env, args[0]); err != nil {
				// A file that exists but cannot be run is dash's
				// `NAME: Permission denied` with 126 (a directory and a
				// non-executable file alike); only a missing one is 127.
				if permissionDenied(hc.Dir, hc.Env, args[0]) {
					fmt.Fprintf(hc.Stderr, "bssh: %q: Permission denied\n", args[0])
					return interp.ExitStatus(126)
				}
				// A word that is exactly a member's name is a machine, not a
				// missing program: leading with `no command` read as "you
				// gave no command" for `bssh demo me 'echo hi'`, though the
				// person did (DM #1364). The machine line says how to run
				// there instead. "bssh:" like every other line bssh prints,
				// so the usage log keeps it as the run's error (design.md,
				// "Usage log").
				if hint, ok := s.memberNamedHint(args[0]); ok {
					fmt.Fprintf(hc.Stderr, "bssh: %q: %s\n", args[0], hint)
					return interp.ExitStatus(127)
				}
				fmt.Fprintf(hc.Stderr, "bssh: %q: no command%s\n", args[0], s.noCommandHint(args[0], hc.Dir))
				return interp.ExitStatus(127)
			}
		}
		return next(ctx, args)
	}
}

// commandMachine picks the machine for a command: the one holding an absolute
// program path, else the one holding the current directory when that machine
// has the bare name, else the first machine in network order that has it.
func (s *session) commandMachine(dir string, env expand.Environ, name string) (member, bool) {
	if strings.ContainsRune(name, '/') {
		path := name
		if !filepath.IsAbs(path) {
			path = filepath.Join(dir, path)
		}
		return s.memberAt(filepath.Clean(path))
	}
	if m, ok := s.memberAt(filepath.Clean(dir)); ok {
		// The member holding the current directory is asked directly, even
		// for a light one whose mount is not on PATH: design says a bare
		// name runs there when the current directory is under it.
		if m.light {
			if s.execOnLight(m, dir, lightPath(env), name) {
				return m, true
			}
		} else if s.hasExec(m, dir, env, name) {
			return m, true
		}
	}
	for _, m := range s.members() {
		if s.hasExec(m, dir, env, name) {
			return m, true
		}
	}
	return member{}, false
}

// currentMachine is the machine holding the shell's current directory: the
// one /<name> the directory is under, or the machine bssh runs on when the
// directory is outside every member's tree.
func (s *session) currentMachine(dir string) member {
	if m, ok := s.memberAt(filepath.Clean(dir)); ok {
		return m
	}
	for _, m := range s.members() {
		if m.local() {
			return m
		}
	}
	return member{}
}

// lightPath is the shell's PATH, with the default when it is empty.
func lightPath(env expand.Environ) string {
	path := env.Get("PATH").String()
	if path == "" {
		return "/bin:/usr/bin"
	}
	return path
}

// hasExec reports whether name is an executable file in m's PATH. A light
// member's tree is not mounted until it is touched (row 10.8), so its PATH is
// asked on the member itself in one command, which also needs no mount.
func (s *session) hasExec(m member, dir string, env expand.Environ, name string) bool {
	path := lightPath(env)
	if m.light {
		// One ssh per bare name per light member is only worth it where
		// the shell's PATH holds the member's mount: a bare name is then
		// meant to run there (design: Light members). Elsewhere it would be
		// a dial on every name for a member that cannot have it.
		if !pathHas(path, m.point) {
			return false
		}
		return s.execOnLight(m, dir, path, name)
	}
	// A relative PATH entry (`.`, `bin`) is a directory of the shell's
	// current directory, as the member sees it (#860).
	here := s.remoteDir(dir, m)
	for _, d := range filepath.SplitList(path) {
		if !filepath.IsAbs(d) {
			d = filepath.Join(here, d)
		}
		if hasExecFile(filepath.Join(m.point, d, name)) {
			return true
		}
	}
	return false
}

// pathHas reports whether point, or a directory under it, is one of the
// entries of a PATH list.
func pathHas(path, point string) bool {
	for _, dir := range filepath.SplitList(path) {
		if dir == point || strings.HasPrefix(dir, point+"/") {
			return true
		}
	}
	return false
}

// elsewhereHint names a member that has an absolute program path this machine
// lacks. A joined command line loses inner quotes, so `/beta/bin/sh -c '/sbin/mount'`
// runs /sbin/mount here; the error then says which path to type instead.
func (s *session) elsewhereHint(name string) string {
	if !filepath.IsAbs(name) {
		return ""
	}
	name = filepath.Clean(name)
	for _, m := range s.members() {
		if !m.local() && hasExecFile(filepath.Join(m.point, name)) {
			return fmt.Sprintf(" (%s runs it on %s)", m.point+name, m.name)
		}
	}
	return ""
}

// noCommandHint says what to try instead of an unknown command name.
//
// A dash-leading word was probably meant as a flag: `bssh home -c '...'`
// (ssh's -c copied onto bssh) names no command here, because bssh takes no
// flags after the network, only a command line or nothing. The quoted form is
// the fix the parse-error hint already names.

// The network's own name is the command's first word in ssh's form
// (`ssh home ls`): once a person is in the shell it names nothing, and
// `bssh home home ls` is the same word twice. The line names the first
// word, not the command.
//
// A word that is exactly a member's name is that machine, not a program:
// `bssh net beta command -v git` means "run it on beta", which bssh spells
// by standing there (`cd /beta`), so the line is fixed from the message.
//
// A path under /<machine> for a machine the network does not have is a
// mistyped member name (or a machine missing from the network file), not a
// missing program: unknownMember names it.
//
// A path that is not under a member at all -- `/nosuchprogram` -- is either
// a program path elsewhere on this machine (spelled wrong) or a bare command
// with a stray leading slash (`bssh home /ls` is not `ls`): the line says
// both, with the members to stand on, so a typo is fixed from it (#1091).
func (s *session) noCommandHint(name, dir string) string {
	if strings.HasPrefix(name, "-") {
		return s.dashWordHint(name)
	}
	// The owner's `home 'df -h / | tail -1'` (inside the shell) quoted the
	// whole line, so it became one word: a name with spaces is no program
	// and no path, and the path hints then said "check the directory it is
	// in". In the shell the quotes are the whole mistake -- the shell parses
	// the line itself -- so name that. The line is not echoed back: the
	// caller's shell already expanded it (`$m` is gone, `cd /$m` reads
	// `cd /`), so a copy of it would run on the driver; the name itself is
	// already quoted in the message's first line. Quoting it again around
	// the whole word (`bssh home '"echo hi"'`) keeps the quotes in the name
	// and fails the same way (the owner's `home '"df ...; done"'` did).
	if strings.ContainsAny(name, " \t") {
		return fmt.Sprintf(" (quoted as one name: the shell already parses the line -- drop the outer quotes and pass it once, single-quoted so your shell keeps $names: bssh %s '<line>')", s.net.Name)
	}
	if hint := s.ownPathHint(name); hint != "" {
		return " (" + hint + ")"
	}
	if unk := s.unknownMember(name); unk != nil {
		return " (" + unk.details() + ")"
	}
	if strings.HasPrefix(name, "/") {
		return s.slashPathHint(name)
	}
	// A member's own name never reaches here: the caller prints the machine
	// line (memberHint) for it instead of `no command` (DM #1364).
	if name == s.net.Name {
		return fmt.Sprintf(" (%s is the network, not a command: `bssh %s ls` runs ls; in a shell run the command itself)", name, name)
	}
	// ssh's form continued into a member: `home/command` looks like a path,
	// but a path without a leading slash is a name to look up, so the line
	// said only `no command`. The first word is the network, which is no
	// directory: say the word to type instead.
	if rest, ok := strings.CutPrefix(name, s.net.Name+"/"); ok && rest != "" {
		for _, m := range s.net.Machines {
			if m.Name == rest {
				return fmt.Sprintf(" (%s is a machine of %s, not a path: cd /%s runs commands there, or bssh %s %s)",
					rest, s.net.Name, rest, s.net.Name, rest)
			}
		}
		return fmt.Sprintf(" (%s is the network, not a member: %s is no path -- run %s, or bssh %s %s to run it there)",
			s.net.Name, name, rest, s.net.Name, rest)
	}
	// A member's name as the first element of a relative path is the same
	// confusion as the network's (`alpha/hostname`): the person meant a path
	// on that member, and the fix is the absolute spelling. Said only when
	// the whole path is no program, so a real relative directory of that
	// name still runs.
	if first, rest, ok := strings.Cut(name, "/"); ok && rest != "" {
		for _, m := range s.net.Machines {
			if m.Name != first {
				continue
			}
			if s.offline[m.Name] {
				return fmt.Sprintf(" (%s is a machine of %s, left out of this session: it does not answer now -- for a path on it, use /%s/%s once it answers)",
					first, s.net.Name, first, rest)
			}
			return fmt.Sprintf(" (%s is a machine of %s, not a directory here: for a path on it, use /%s/%s; or cd /%s and run it there)",
				first, s.net.Name, first, rest, first)
		}
	}
	if strings.ContainsRune(name, '/') {
		return s.relativePathHint(name, dir)
	}
	// A bare name was looked up on every machine that could be asked. The
	// machine list never helps find a program, so the line names what does:
	// a typo, or the member that has it (cd there). A machine left out of
	// the session was not searched: name it as the member-name branch does,
	// instead of claiming it has nothing (#1031).
	if !strings.ContainsRune(name, '/') {
		// A near miss of a member's name is the typo itself: the owner's
		// `alpa uname` said only `no command`, while `cd /alpa`
		// would have said which machine exists. Name that machine, and
		// what it is (mounted, offline, not joined), before the generic
		// next steps.
		if near := s.nearestMember(name); near != "" {
			return fmt.Sprintf(" (%s is no machine of %s: did you mean %s? %s)", name, s.net.Name, near, s.memberHint(near))
		}
		return s.bareNameHint(name)
	}
	return ""
}

// ForwardFlag is ssh's port forwarding flag at the start of name: -L, -R or
// -D, alone or with its spec attached (-L8080:localhost:80), which is how
// ssh also takes it. The flag itself is name[:2].
func ForwardFlag(name string) bool {
	return len(name) >= 2 && (name[:2] == "-L" || name[:2] == "-R" || name[:2] == "-D")
}

// dashWordHint: a dash-leading word after the network is not bssh's flag --
// bssh's own are before the network word -- so the line names what to type
// instead and where the flags do go (the owner tried `home -h`,
// `home --version` and `home -x`).
func (s *session) dashWordHint(name string) string {
	// -L, -R and -D are ssh's port forwarding flags: bssh has none, and sh
	// has no -L either, so quoting the line would still fail. The network
	// slot says so (DM #1344); this one said only "quote it", which read as
	// "then -L works" (DM #1365). The attached spec (-L8080:host:80) is the
	// same flag, and got the same misleading line.
	if ForwardFlag(name) {
		return fmt.Sprintf(" (%s is not a command: bssh has no port forwarding, and %s is ssh's flag, not a shell's; bssh's own flags come before the network, e.g. bssh --help, bssh --version)", name, name[:2])
	}
	// sh takes -c and little else of these: naming `sh -c "..."` for -L sent
	// the owner to `sh: 0: Illegal option -L` (DM #1344, the same lesson as
	// the network slot). The quoted form works for any word only as
	// `PROGRAM -L ...`, so every other word names a program placeholder.
	form := "bssh " + s.net.Name + " 'sh -c \"...\"'"
	if name != "-c" {
		form = "bssh " + s.net.Name + " 'PROGRAM " + name + " ...'"
	}
	return fmt.Sprintf(" (quote the command line: %s; bssh's own flags come before the network, e.g. bssh --help, bssh --version)", form)
}

// bareNameHint is the line for a bare name no machine has: it says the name
// was not found on the network, names the machines that were not checked, and
// gives what does help -- a spelling fix, or the member that has it (cd
// there). The machine list never helps find a program. A machine left out of
// the session was not searched: name it as the member-name branch does,
// instead of claiming it has nothing (#1031). When every machine is left out,
// `cd /<machine>` is the one command that cannot work, so the line names what
// can instead, and a member skipped by BSSH_SKIP is not called one that does
// not answer (DM #1142). Short and plain: the owner's DM #1158 said the long
// parenthetical buries the simple answer.
func (s *session) bareNameHint(name string) string {
	var leftOut []string
	for _, m := range s.net.Machines {
		if s.offline[m.Name] {
			leftOut = append(leftOut, m.Name)
		}
	}
	// A word in capitals is no program and no machine: it is the
	// placeholder bssh's own hint prints (`bssh home 'PROGRAM -L ...'`), so
	// the owner typed the hint's shape instead of the program (usage class
	// 0143a4c3). Say that, and give the real word.
	if name == strings.ToUpper(name) && strings.Trim(name, "ABCDEFGHIJKLMNOPQRSTUVWXYZ_") == "" {
		return fmt.Sprintf(" (%s is a placeholder, not a program: type the program's name, e.g. bssh %s 'ls -L ...')", name, s.net.Name)
	}
	// A bare word is read as a machine name too (`bssh home nosuchmachine
	// uptime`, DM #1358), so the line says the name is no machine of the
	// network before it says no machine had it as a command.
	noMachine := fmt.Sprintf("%s is no machine of %s", name, s.net.Name)
	if len(leftOut) == 0 {
		return fmt.Sprintf(" (%s, and no machine has it: check the spelling, or cd /<machine> and run it there; bssh show %s lists the machines)",
			noMachine, s.net.Name)
	}
	skipped, _ := s.net.ApplySkip(s.opts.Skip)
	skippedSet := map[string]bool{}
	for _, skipName := range skipped {
		skippedSet[skipName] = true
	}
	named := make([]string, len(leftOut))
	for i, m := range leftOut {
		named[i] = m
		if skippedSet[m] {
			named[i] += " (skipped)"
		}
	}
	// Two or more machines read as one line: name the list, then say they
	// were not checked, with the verbs agreeing (#1135: "alpha, beta ... it
	// does not answer" read as one machine).
	they, were, do := "it", "was", "does"
	if len(leftOut) > 1 {
		they, were, do = "they", "were", "do"
	}
	why := they + " " + do + " not answer"
	fix := "check the spelling, or cd /<machine> and run it there"
	if len(skipped) > 0 {
		if len(skipped) == len(leftOut) {
			why = they + " " + were + " skipped"
		} else {
			why = "the skipped ones are skipped, the rest do not answer"
		}
		fix = "check the spelling, or unset BSSH_SKIP and run it again"
	} else if len(leftOut) == len(s.net.Machines) {
		fix = "check the spelling, or run it again once a machine answers"
	}
	return fmt.Sprintf(" (%s, and not found on %s: %s %s not checked: %s; %s, bssh show %s lists the machines)",
		noMachine, s.net.Name, strings.Join(named, ", "), were, why, fix, s.net.Name)
}

// memberNamedHint is memberHint for a word that is exactly a member's name,
// and whether it is: a member is a machine, not a program.
func (s *session) memberNamedHint(name string) (string, bool) {
	for _, m := range s.net.Machines {
		if m.Name == name {
			return s.memberHint(name), true
		}
	}
	return "", false
}

// memberHint says what /<name> is for a member: mounted, offline, light,
// or not joined yet. It is the fix line for a name typed as a command.
func (s *session) memberHint(name string) string {
	for _, m := range s.net.Machines {
		if m.Name != name {
			continue
		}
		// /<name> is the member's tree only when something made it: join
		// mounts it on the driver, and a light member's mount is taken on
		// first use. A line naming `cd /<name>` as the fix is wrong
		// whenever it is not there -- and a plain directory of the host is
		// not it either: /home is the driver's own home, so `cd /home`
		// there runs nothing on the member `home`.
		// A mount left at /<name> that cannot be read is a dead mount, not
		// a member waiting for its first mount: "cd /<name> takes its
		// mount" sent the owner to a cd that answers EIO (the router,
		// 2026-12-21), and the fix is to unmount. Checked before the dial,
		// as mountLazy and show do (#1177), so a hung mount costs the
		// bounded stat, not the TCP timeout.
		if point, ok := s.memberPoint(m); ok && deadMount(point) {
			return deadMountError{name: m.Name}.Error()
		}
		if s.offline[m.Name] {
			return fmt.Sprintf("%s is a machine of %s, left out of this session: it does not answer now%s",
				name, s.net.Name, leftoverSuffix(name, s.offline[name]))
		}
		if s.memberMounted(m) {
			return fmt.Sprintf("%s is a machine of %s, not a command: `cd /%s` runs commands there; write files under $HOME there",
				name, s.net.Name, name)
		}
		if m.Light() {
			return fmt.Sprintf("%s is a machine of %s, not mounted yet: `cd /%s` takes its mount on first use",
				name, s.net.Name, name)
		}
		// JoinHint, not a literal join: in a mind's wake bssh refuses join,
		// so the line names the owner's act there too (#843), outside the
		// backticks so the command stays copyable (#1173).
		return fmt.Sprintf("%s is a machine of %s, but /%s is not here: run `%s`%s first, then `cd /%s` runs commands there",
			name, s.net.Name, name, JoinHint(s.net.Name), JoinNote(), name)
	}
	return ""
}

// memberPoint is where /<name> is when this session manages the mount: the
// lazy member's own point for a light member (mountAll makes one for every
// light member of the session). A point the session knows nothing about is
// not checked for a dead mount: a directory of the host with a member's name
// is not that member's tree, the same reason memberMounted compares devices.
func (s *session) memberPoint(m netfile.Machine) (string, bool) {
	if l, ok := s.lazy[m.Name]; ok && l.point != "" {
		return l.point, true
	}
	return "", false
}

// nearestMember is the one machine whose name is a small edit away from
// name (`alpa` for `alpha`), or the empty string: netfile.NearName decides,
// over this network's machine names.
func (s *session) nearestMember(name string) string {
	names := make([]string, len(s.net.Machines))
	for i, m := range s.net.Machines {
		names[i] = m.Name
	}
	return netfile.NearName(name, names)
}

// slashPathHint explains a missing program named by an absolute path that is
// not under any member (the member cases, mounted or not, are decided
// before this). A leading slash is either a real path on this machine or a
// bare command typed with one (`/ls`): both readings are named, with the
// members to stand on, since `cd /beta` is where a program of another
// machine is run (#1091). A member that has the program is named first.
// A rest with a slash in it is no word to look up, so only the members to
// stand on are named then (DM #1147).
func (s *session) slashPathHint(name string) string {
	if e := s.elsewhereHint(name); e != "" {
		return e
	}
	names := make([]string, 0, len(s.net.Machines))
	for _, m := range s.net.Machines {
		if s.offline[m.Name] {
			continue
		}
		names = append(names, m.Name)
	}
	list := strings.Join(names, ", ")
	if list == "" {
		list = "none answers now"
	}
	// Dropping the leading slash only helps when the rest is a word to look
	// up: /<network>/... would then name the network as a directory, which
	// no hint accepts either (a /<network>/<someone>/... path on a network
	// named like a machine's home got "run <network>/..." and then "<network>
	// is the network, not a member" from that very spelling). A rest with a
	// slash in it (/alpha/usr/bin/pwd) is a relative path, which no lookup
	// accepts either (DM #1147: the line said "drop the leading slash to run
	// alpha/usr/bin/pwd", and that said "check the directory it is in"), so
	// then the members to stand on are the only next step.
	rest := strings.TrimPrefix(name, "/")
	first, tail, nested := strings.Cut(rest, "/")
	if first == s.net.Name {
		return fmt.Sprintf(" (no program at %s: a path is not a command here -- %s is the network, not a directory: run the program itself, or cd /<machine> (%s) and run it there)",
			name, s.net.Name, list)
	}
	if nested && tail != "" {
		return fmt.Sprintf(" (no program at %s: a path is not a command here -- cd /<machine> (%s) and run it there, or run the program by a path under the machine that has it)",
			name, list)
	}
	return fmt.Sprintf(" (no program at %s: a path is not a command here -- drop the leading slash to run %s, or cd /<machine> (%s) and run it there)",
		name, rest, list)
}

// relativePathHint explains a missing program named by a relative path
// (./x, sub/x). It is resolved from the shell's directory, so the line names
// that directory: the owner's bssh-test/hd.sh existed one level up from the
// checkout and the line said only "check the directory it is in" (DM
// #1230). Left bare, `./count.sh` said only `no command`.
func (s *session) relativePathHint(name, dir string) string {
	var names []string
	for _, m := range s.net.Machines {
		if !s.offline[m.Name] {
			names = append(names, m.Name)
		}
	}
	list := strings.Join(names, ", ")
	if list == "" {
		list = "none answers now"
	}
	if dir == "" {
		return fmt.Sprintf(" (no program at %s: a path is not a command here -- check the directory it is in, or cd /<machine> (%s) and run it there)",
			name, list)
	}
	return fmt.Sprintf(" (no program at %s: a path is not a command here -- it is looked up from %s: check that directory, or cd /<machine> (%s) and run it there)",
		name, dir, list)
}

// ownPathHint explains a missing program named by a path under this machine's
// own name, /<own name>/...: join makes that a link to / (row 1.5), so the
// path is the driver's own /... and only a program there can run. A person
// who typed /alpha/hostname meant alpha's /hostname, but alpha is this
// machine, whose hostname is /usr/bin/hostname, not /hostname: the line says
// what the path is and which spelling works. Empty for every other name.
func (s *session) ownPathHint(name string) string {
	if !strings.ContainsRune(name, '/') {
		return ""
	}
	for _, m := range s.net.Machines {
		if !m.Local() {
			continue
		}
		// Only when /<name> is really there: on a network that was never
		// joined it is not, and the line must not claim it is.
		path := filepath.Clean(name)
		if !strings.HasPrefix(path, "/"+m.Name+"/") || !s.memberMounted(m) {
			return ""
		}
		// /<name> is a link to /, so the path it names is the rest at /.
		rest := strings.TrimPrefix(path, "/"+m.Name+"/")
		base, _, _ := strings.Cut(rest, "/")
		if isBuiltin(base) || interp.IsBuiltin(base) {
			return fmt.Sprintf("/%s is / on %s, so this is %s, not a program: %s is the shell's own command, so run it by itself (%s ...), not by its path",
				m.Name, m.Name, strings.TrimPrefix(path, "/"+m.Name), base, base)
		}
		return fmt.Sprintf("/%s is / on %s, so this is %s, not a program: for a command, cd /%s and run it, or type its real path",
			m.Name, m.Name, strings.TrimPrefix(path, "/"+m.Name), m.Name)
	}
	return ""
}

// memberMounted reports whether /<name> is really the member's tree in this
// session, not merely a directory of the host carrying its name. join makes
// it a symlink to / on the member itself and a mount elsewhere; the mounts
// this session made are the ones it knows about (a member mounted by
// another session is still on a device of its own).
func (s *session) memberMounted(m netfile.Machine) bool {
	point := "/" + m.Name
	for _, sm := range s.shared {
		if sm.point == point {
			return true
		}
	}
	if l, ok := s.lazy[m.Name]; ok && l.sm != nil {
		return true
	}
	info, err := os.Lstat(point)
	if err != nil {
		return false
	}
	if info.Mode()&os.ModeSymlink != 0 {
		// join's /<own name> -> / is a way back to the driver itself: on
		// the driver that is the whole tree, so `cd /<name>` does stand on
		// the machine. Any other link is only what it points at.
		target, err := os.Readlink(point)
		return err == nil && filepath.Clean(target) == "/"
	}
	if !info.IsDir() {
		return false
	}
	// A mount another session made is still a mount: it is on a device of
	// its own, unlike the driver's ordinary directories.
	var here, root syscall.Stat_t
	if err := syscall.Stat(point, &here); err != nil {
		return false
	}
	if err := syscall.Stat("/", &root); err != nil {
		return false
	}
	return here.Dev != root.Dev
}

// unknownMachineError is what a path under a name that is no machine of the
// network fails with: `cat /nope/etc/hostname` would otherwise say only "No
// such file or directory", which reads as a missing file on a real machine.
type unknownMachineError struct{ name, net, members, path, near string }

// Error is the redirect open error's text ("cannot create FILE: ..."): the
// machine, the others it has and how to list them, as the read line says. The
// bare name said no fix at all (`me is not a machine of home`), while
// `cat /me/x` on the same path listed them (usage class 0dd75b5e).
func (e *unknownMachineError) Error() string {
	return e.machineHint()
}

// PathReason: cd prints this instead of dash's "can't cd to PATH", which it
// uses for every OS failure. It leads with the ordinary error for the path, as
// any shell would word it, and keeps the machine list in parentheses: the path
// may be a file under a directory that is not there, and a person who only
// mistyped the file must hear that first (#997).
func (e *unknownMachineError) PathReason() error {
	return errors.New(e.path + ": No such file or directory (" + e.machineHint() + ")")
}

// machineHint is which machines the network has and the command that lists
// them, so a typo in a machine name is fixed from the line alone. A name one
// edit from a member's (near) is named first: the list alone made the person
// compare /mesh-hom with every entry.
func (e *unknownMachineError) machineHint() string {
	if e.near != "" {
		return fmt.Sprintf("%s is not a machine of %s: did you mean %s? it has %s; bssh show %s lists them",
			e.name, e.net, e.near, e.members, e.net)
	}
	return fmt.Sprintf("%s is not a machine of %s: it has %s; bssh show %s lists them",
		e.name, e.net, e.members, e.net)
}

// details is the whole message, without parentheses, for the `no command`
// line: there a program path under the name is already gone, so the machine
// list comes first. It also says the path itself does not exist: the name may
// be a machine the person mistyped, but it may just as well be a file under a
// directory that is not there, and the machine list alone never told the
// second person anything about their file (#968).
func (e *unknownMachineError) details() string {
	return e.machineHint() + ", and " + e.path + " does not exist"
}

// unknownMember returns the machine in a /<machine>/... path when the network
// has no machine by that name, else nil. A path with no second element
// (/nope, /) has no machine to place and is an ordinary path, as is one under
// a member, including one left out of this session: that member is known, and
// a mistyped path under it must not be answered with "is offline".
func (s *session) unknownMember(p string) *unknownMachineError {
	rest, ok := strings.CutPrefix(filepath.Clean(p), "/")
	if !ok {
		return nil
	}
	want, _, hasRest := strings.Cut(rest, "/")
	if want == "" || (!hasRest && s.nearestMember(want) == "") {
		// A one-element path (/nonexistent-file) is an ordinary file
		// path unless it is one edit from a member's name: `cd /mesh-hom`
		// said only "can't cd", while /mesh-hom/x said did you mean.
		return nil
	}
	names := make([]string, 0, len(s.net.Machines))
	for _, m := range s.net.Machines {
		if m.Name == want {
			return nil
		}
		names = append(names, m.Name)
	}
	// A directory of that name in / is a real one, not a machine: every
	// member's own / is here when joined, and on a network that mounts
	// nothing (one machine, a test) the system's / is what bssh sees. The
	// same for a directory on any member, so a shared tree holding another
	// machine's / is read, not refused.
	if _, err := os.Lstat("/" + want); err == nil {
		return nil
	}
	// A member that is not mounted here has no directory either; looking
	// there would take a light member's mount on every path checked.
	for _, m := range s.members() {
		if !m.local() {
			continue
		}
		if info, err := os.Stat(m.point + "/" + want); err == nil && info.IsDir() {
			return nil
		}
	}
	return &unknownMachineError{name: want, net: s.net.Name, members: strings.Join(names, ", "), path: filepath.Clean(p), near: s.nearestMember(want)}
}

// bareUnknownMember is unknownMember for a one-element path (/nomachine) that
// the stat handler already found missing: cd and `test -d` on it said only
// "can't cd" or answered false, naming nothing to try (novice T11). It is a
// machine name only when the network has no member by it, it is no near miss
// of one (that has its own did-you-mean line from unknownMember), and /<name>
// is no real directory on this machine or a local member (/tmp is an ordinary
// path). Only stat asks: a program's argument keeps its own line, as README
// says for `cat /nosuch_xyz`.
func (s *session) bareUnknownMember(p string) *unknownMachineError {
	p = filepath.Clean(p)
	if !strings.HasPrefix(p, "/") || strings.Contains(strings.TrimPrefix(p, "/"), "/") {
		return nil
	}
	want := strings.TrimPrefix(p, "/")
	if want == "" || s.nearestMember(want) != "" {
		return nil
	}
	names := make([]string, 0, len(s.net.Machines))
	for _, m := range s.net.Machines {
		if m.Name == want {
			return nil
		}
		names = append(names, m.Name)
	}
	if _, err := os.Lstat(p); err == nil {
		return nil
	}
	for _, m := range s.members() {
		if !m.local() {
			continue
		}
		if info, err := os.Stat(m.point + "/" + want); err == nil && info.IsDir() {
			return nil
		}
	}
	return &unknownMachineError{name: want, net: s.net.Name, members: strings.Join(names, ", "), path: p}
}

// unknownHint is the message when a program or one of its arguments is under
// a machine the network does not have, else the empty string. The command
// does not run: the program's own "No such file or directory" would blame the
// file, and a path under a missing machine is a typo in the name or a machine
// missing from the network file, which only bssh can tell.
//
// The line leads with the ordinary error for the path, as any shell words it,
// and keeps the machine list in parentheses (#1100): `cat /no/such/file` read
// as "no is not a machine" first, when the file may just as well be missing
// under a directory that is not there. Only the parenthetical is bssh's.
func (s *session) unknownHint(args []string) string {
	// Only a program that opens its arguments gets this, as for an unjoined
	// member (#1045): dirname and basename split the string and never touch
	// the file, so /nope/x is just text to them.
	if !opensArgs(args[0]) {
		return ""
	}
	// The program word itself under no machine: checking only the operands
	// blamed the argument's path and hid that the program's own machine does
	// not exist (`/me/count.sh /me/five.txt` said `/me/five.txt: No such file
	// or directory`, DM #1336). It keeps the `no command (...)` line a program
	// path alone already gets -- the machine list, and that the path does not
	// exist -- with 127, the status of a command not found, and no argument is
	// named as the problem.
	if s.unknownMember(args[0]) != nil {
		return ""
	}
	for _, a := range operandArgs(args) {
		if unk := s.unknownMember(a); unk != nil {
			return unk.PathReason().Error()
		}
	}
	return ""
}

// execOnLight asks the light member itself whether name runs from its PATH:
// one command, no mount (row 10.8). A member that does not answer is no
// reason to fail the command here; the run itself then reports it.
func (s *session) execOnLight(m member, dir, path, name string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), reachWait)
	defer cancel()
	// Each entry is quoted on its own: a quoted word is not split by IFS,
	// so quoting the whole list would loop once over "a:b" and find a bare
	// name only when PATH is exactly one directory.
	dirs := make([]string, 0, len(filepath.SplitList(path)))
	for _, dir := range lightPathDirs(path, m.point) {
		dirs = append(dirs, shellQuote(dir))
	}
	// A relative PATH entry is resolved from the shell's directory on the
	// member, as the shell itself would (#860).
	argv := lightArgv(netfile.Machine{Name: m.name, Host: m.host, ADB: m.adb}, []string{
		"cd " + shellQuote(m.lightDir(dir)) + " && IFS=:; for d in " + strings.Join(dirs, " ") +
			"; do [ -x \"$d\"/" + shellQuote(name) + " ] && exit 0; done; exit 1",
	})
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.SysProcAttr = childAttr()
	return cmd.Run() == nil
}

// lightPathDirs maps PATH entries from the driver's view to the light
// member's: /<name>/... is under its mount, and on the member itself that is
// just /.... Other entries are system paths that mean the same on the member.
func lightPathDirs(path, point string) []string {
	dirs := filepath.SplitList(path)
	if point == "" {
		return dirs
	}
	out := make([]string, 0, len(dirs))
	for _, dir := range dirs {
		switch {
		case dir == point:
			dir = "/"
		case strings.HasPrefix(dir, point+"/"):
			dir = strings.TrimPrefix(dir, point)
		}
		out = append(out, dir)
	}
	return out
}

// hasExecFile reports whether path is an executable file, not a directory.
// A member's file comes over sshfs, which may refuse to read a symlink
// (busybox links /bin/cat to /bin/busybox and readlink gets EPERM), so a link
// whose target cannot be read is judged by its own mode: a link is executable
// when it is followed by the kernel on the member, which is where the command
// runs. A dangling link is still not a program.
func hasExecFile(path string) bool {
	info, err := os.Stat(path)
	if err == nil {
		return !info.IsDir() && info.Mode()&0o111 != 0
	}
	linfo, lerr := os.Lstat(path)
	if lerr != nil || linfo.Mode()&os.ModeSymlink == 0 {
		return false
	}
	target, lerr := os.Readlink(path)
	if lerr != nil {
		// The link cannot be read here; a link that was made to be run is.
		return linfo.Mode()&0o111 != 0
	}
	if !filepath.IsAbs(target) {
		target = filepath.Join(filepath.Dir(path), target)
	}
	tinfo, terr := os.Stat(target)
	return terr == nil && !tinfo.IsDir() && tinfo.Mode()&0o111 != 0
}

// permissionDenied reports whether name, which the shell could not run in its
// directory dir, exists anyway: a directory or a file without the execute bit,
// which dash calls `NAME: Permission denied` with 126. A name with a slash is
// checked under dir; a bare name in each PATH entry, a relative one under dir.
func permissionDenied(dir string, env expand.Environ, name string) bool {
	if strings.ContainsRune(name, '/') {
		if filepath.IsAbs(name) {
			return notRunnable(name)
		}
		return notRunnable(filepath.Join(dir, name))
	}
	for _, d := range filepath.SplitList(lightPath(env)) {
		if !filepath.IsAbs(d) {
			d = filepath.Join(dir, d)
		}
		if notRunnable(filepath.Join(d, name)) {
			return true
		}
	}
	return false
}

// notRunnable is permissionDenied for one path.
func notRunnable(path string) bool {
	info, err := os.Stat(path)
	return err == nil && (info.IsDir() || info.Mode()&0o111 == 0)
}

// runOn runs args on m over SSH, from the interpreter's directory, with its
// stdio. Every path is passed as it is: join gives m this machine's tree at
// /<driver>, and m's own tree is the same at /<m> and at /, so the shell's
// cwd and its arguments mean the same file there.
//
// A light member has nothing created on it, so it has no /<name> link and no
// /<driver> mount: a path under /<name> loses that prefix (it is the same file
// at / there), and the driver's own paths are not on it at all, so it starts
// at /. Only the program path is rewritten; arguments stay as written (design:
// Light members).
func (s *session) runOn(ctx context.Context, hc interp.HandlerContext, m member, args []string) error {
	dir := s.remoteDir(hc.Dir, m)
	if m.light {
		dir = m.lightDir(hc.Dir)
		if strings.HasPrefix(args[0], m.point+"/") {
			args = append([]string{strings.TrimPrefix(args[0], m.point)}, args[1:]...)
		}
	}
	remote := remoteCommand(hc.Dir, dir, m, args, hc.Env.Get("TERM").String(), s.currentMachine(hc.Dir).name != m.name)
	// A command whose input and output are both the user's terminal gets a
	// real terminal on m (design: Terminals); any other gets none, so pipes
	// carry bytes unchanged and stderr stays apart.
	argv := sshArgv(m.host, isTerminal(hc.Stdin) && isTerminalWriter(hc.Stdout), remote)
	if m.adb != "" {
		// adb hands the rest of the line to the device's shell as one string.
		argv = []string{"adb", "-s", m.adb, "shell", remote}
	}
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Stdin = hc.Stdin
	cmd.Stdout = hc.Stdout
	cmd.Stderr = hc.Stderr
	// The ssh process dies with bssh: a killed session must not leave a
	// remote program (less, say) painting over the restored terminal.
	cmd.SysProcAttr = childAttr()
	// A session ended from outside (internal/session/session.go) cancels ctx:
	// the connection is closed now, not after its keepalive bound, and the
	// program on the far side is ended with it.
	cmd.WaitDelay = 5 * time.Second
	hc.ReportBgStart(0) // the ssh client is not the program the user asked for
	err := cmd.Run()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		code := exit.ExitCode()
		if code < 0 || code > 255 {
			code = 1
		}
		return interp.ExitStatus(code) //nolint:gosec // bounded just above
	}
	if err != nil {
		fmt.Fprintf(hc.Stderr, "bssh: %s: %v\n", m.name, err)
		return interp.ExitStatus(127)
	}
	return nil
}

// remoteCommand is the line ssh runs on member m for args, from dir, which is
// localDir as m sees it (remoteDir).
//
// The cd comes first and is the only thing that may stop the command: a
// directory that does not exist on m (a driver path when m has no reverse
// mount of this machine, or a member left out) is reported instead of
// silently running the command somewhere else, and the "running on" notice
// is only printed once the cd succeeded, so it never claims a command ran on
// m when it did not (#934).
//
// When the mapping changed the path, the message names both: the owner typed
// localDir (say /tmp) and the member sees /<driver>/tmp, which alone reads as if
// they had asked for a path they never typed.
//
// A TERM the member knows goes on the exec, the last simple command: an
// assignment at the front of the line is a syntax error before `if` (#1013).
func remoteCommand(localDir, dir string, m member, args []string, term string, announce bool) string {
	msg := "bssh: cannot cd to " + dir + " on " + m.name
	if dir != localDir {
		msg += " (your directory " + localDir + ", which " + m.name + " sees there)"
	}
	remote := "if ! cd " + shellQuote(dir) + " 2>/dev/null; then echo " +
		shellQuote(msg) + " >&2; exit 1; fi; "
	if announce {
		remote += "echo " + shellQuote("bssh: "+args[0]+": running on "+m.name) + " >&2; "
	}
	if t, ok := knownTerm(term, m.point); ok {
		remote += "TERM=" + shellQuote(t) + " "
	}
	return remote + "exec " + shellJoin(args)
}

// sshArgv is the ssh command that runs remote on host. A vanished machine
// must not hold an interactive program or the shell (design rule 7): the
// keepalive ends a silent connection after 5 s * 3 = 15 s, and a dead one
// after 5 s * 6 = 30 s, both bounded.
func sshArgv(host string, tty bool, remote string) []string {
	argv := []string{
		"ssh",
		"-o", "ServerAliveInterval=5",
		"-o", "ServerAliveCountMax=3",
		"-o", "ConnectTimeout=10",
	}
	if tty {
		argv = append(argv, "-t")
	}
	return append(argv, host, remote)
}

// remoteDir is the directory the shell is in, as m sees it. A directory under
// a member's tree (/beta/x) is the same path there, and m's own name is a link
// to / on m, so those pass unchanged. A directory outside every member's tree
// is on the machine bssh runs on: m sees that machine at /<driver>, so /home/x
// becomes /<driver>/home/x. Without a local member there is no such mount, and
// the directory is used as it is.
//
// A light member is never joined and has nothing created on it, so it has no
// /<driver>: mapping into it would cd to a path that does not exist. It gets
// the directory as written, and a program under /<name>/ runs there with the
// current directory when that is under the member (the common case).
func (s *session) remoteDir(dir string, m member) string {
	if m.local() || m.light {
		return dir
	}
	if _, ok := s.memberAt(filepath.Clean(dir)); ok {
		return dir
	}
	for _, local := range s.members() {
		if local.local() {
			return local.point + dir
		}
	}
	return dir
}

// lightDir is dir as a light member sees it: a path under the member's own
// tree /<name> is the same file at / there, since nothing was joined on it.
// Anything else (a driver path) does not exist on the member, so it starts at
// / and a relative path among the program's arguments still resolves there.
func (m member) lightDir(dir string) string {
	p := filepath.Clean(dir)
	if p == m.point {
		return "/"
	}
	if strings.HasPrefix(p, m.point+"/") {
		return strings.TrimPrefix(p, m.point)
	}
	return "/"
}

// shellQuote quotes one word for a POSIX shell.
func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// shellJoin quotes words for a POSIX shell.
func shellJoin(words []string) string {
	quoted := make([]string, len(words))
	for i, w := range words {
		quoted[i] = shellQuote(w)
	}
	return strings.Join(quoted, " ")
}

// builtinNames are the commands mvdan's interpreter runs itself, so they are
// the shell's own and never a program to look for on a machine.
var builtinNames = map[string]bool{
	"break": true, "cd": true, "continue": true, "echo": true, "eval": true,
	"exec": true, "exit": true, "export": true, "false": true, "getopts": true,
	"let": true, "printf": true, "pwd": true, "read": true, "return": true,
	"set": true, "shift": true, "source": true, "test": true, "[": true,
	"times": true, "trap": true, "true": true, "type": true, "unalias": true,
	"unset": true, "wait": true, ".": true, ":": true,
}

// isBuiltin reports whether name is one of the shell's own commands.
func isBuiltin(name string) bool { return builtinNames[name] }

// stringOnlyNames are programs that only read the text of their arguments:
// they never open a path, so a path under an unjoined member is just a string
// they split, not a file they would fail to find (#1045). A name with a slash
// is not one of these: /bin/dirname is still dirname, decided by its last
// element.
var stringOnlyNames = map[string]bool{"dirname": true, "basename": true}

// scriptArgNames are programs whose first operand is program text, not a
// path: awk's program, sed's script, grep's pattern. `awk /x/ y` splits y as
// the program's text and opens nothing named /x/, so the unjoined-member and
// unknown-machine hints must not read /x/ as a path (the owner's
// `awk "/x/ y"` was refused with a machine list).
var scriptArgNames = map[string]bool{
	"awk": true, "gawk": true, "mawk": true, "sed": true,
	"grep": true, "egrep": true, "fgrep": true,
}

// linkArgNames are programs whose operands are not all paths to open: ln's
// first operand is the link target, which `ln -s` never opens (it may not
// exist yet, or may live on another machine), and its last is the link it
// creates.
var linkArgNames = map[string]bool{"ln": true}

// shellArgNames are shells, whose words are not all paths: after -c the next
// word is the program text and every word after it is $0, $1, ..., the script
// name and its arguments, which the shell never opens; after -s (or with no
// script word) it reads its program from stdin and the words are the same
// parameters. A script word is opened, but a shell that cannot open it exits
// 2 with its own line, not 1 with bssh's machine hint, so the script is left
// to the shell too. `sh -c 'echo hi' /nope/x.sh` prints hi in every shell,
// while bssh refused it (corpus case sh-script-operand, DM #1296).
var shellArgNames = map[string]bool{
	"sh": true, "bash": true, "dash": true, "ash": true, "zsh": true, "ksh": true, "mksh": true,
}

// operandArgs are the arguments of args[0] that may be paths: everything
// after the program, minus the program text of a program that takes it as an
// operand. Program text comes from -e/-f (or joined: -e/x/p, or the long
// --regexp/--file/--expression) and from the first non-flag operand when no
// -e/-f gave it; the value of -v/-F/--assign/--field-separator (-F:, -v x=1)
// is not a path either, nor grep's context count, match limit, device action
// or directory action (-A 2, -m 1, -iA2, -d skip, --after-context 2), and after
// `--` every word is an operand. Other flags are flags alone: that is a limit
// of this check, not of the run.
func operandArgs(args []string) []string {
	if linkArgNames[filepath.Base(args[0])] {
		return linkArgs(args)
	}
	if shellArgNames[strings.TrimPrefix(filepath.Base(args[0]), "-")] {
		// A shell opens only its script word, and that one it reports itself,
		// in its own wording and status: bssh has nothing to add before it
		// runs. After -c the words are $0, $1, ..., which it never opens.
		return nil
	}
	if !scriptArgNames[filepath.Base(args[0])] {
		return args[1:]
	}
	out := make([]string, 0, len(args)-1)
	// text: -e/-f gave the program. value: the next word is a flag's value.
	// valuePath: that value is a file the program opens (a pattern file), so
	// it is a path to check. end: `--` was seen, so every word after it is an
	// operand.
	text, value, valuePath, end := false, false, false, false
	for _, a := range args[1:] {
		if value {
			// The value of -e/-f/-v/-F/-A/-B/-C/-m/-d: program text or
			// a setting, never a path, except a pattern file (-f FILE),
			// which the program opens.
			if valuePath {
				out = append(out, a)
			}
			value, valuePath = false, false
			continue
		}
		// After `--` every word is an operand, even one that looks like a
		// flag: `grep -- -e /nope/x FILE` has -e as the pattern and
		// /nope/x as a file grep opens. The first operand is still program
		// text when no -e/-f gave it.
		if end {
			if !text {
				text = true
				continue
			}
			out = append(out, a)
			continue
		}
		if a == "--" {
			end = true
			continue
		}
		switch kind, isText := flagKind(a); kind {
		case valueNext:
			value, text = true, text || isText
		case valueFilePath:
			value, valuePath, text = true, true, text || isText
		case valueJoined:
			// The pattern file may be joined to its flag (-f/x,
			// --file=/x): grep opens it, so the rest is a path to
			// check too. -e/x is program text alone.
			if p, ok := joinedPathValue(a); isText && ok {
				out = append(out, p)
			}
			text = text || isText
		default:
			// A word that is no flag before the program text is the
			// program itself; every other word is a possible path.
			if !text && !strings.HasPrefix(a, "-") {
				text = true
				continue
			}
			out = append(out, a)
		}
	}
	return out
}

// joinedPathValue is the path a flag word carries when its value is joined to
// it and that value is a file the program opens: -f/x and --file=/x are the
// pattern file. -e/x is program text, not a path.
func joinedPathValue(a string) (string, bool) {
	if rest, ok := strings.CutPrefix(a, "--file="); ok {
		return rest, true
	}
	if strings.HasPrefix(a, "-f") && !strings.HasPrefix(a, "--") {
		return a[2:], true
	}
	return "", false
}

// linkArgs are ln's operands that it opens. A symbolic link's target is not
// opened (`ln -s /nope/x LINK` makes the link, dangling), so with -s only
// the last operand, the link or the directory it goes in, may be a path,
// and `ln -s TARGET` alone opens nothing: the link is TARGET's basename in
// the current directory. With -t DIR every operand is a target and DIR is
// the only path. A hard link opens its source too. Flags are not operands:
// -s may be part of a cluster (-sf) and --symbolic is its long name, and
// `--` ends them. The word after -t or -S (no such word joined) is the
// flag's value, not an operand.
func linkArgs(args []string) []string {
	sym, target, end, value := false, "", len(args), -1
	for i := 1; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			end = i
			break
		}
		if len(a) < 2 || a[0] != '-' {
			continue
		}
		next := ""
		if i+1 < len(args) {
			next = args[i+1]
		}
		s, t, takesNext := lnFlag(a, next)
		sym = sym || s
		if t != "" {
			target = t
		}
		if takesNext {
			value = i + 1
			i++
		}
	}
	var op []string
	for i := 1; i < end; i++ {
		if i == value {
			continue
		}
		if a := args[i]; len(a) < 2 || a[0] != '-' {
			op = append(op, a)
		}
	}
	// After `--` every word is an operand, even one that looks like a flag.
	if end < len(args) {
		op = append(op, args[end+1:]...)
	}
	if target != "" {
		return []string{target}
	}
	if sym {
		if len(op) < 2 {
			return nil
		}
		return op[len(op)-1:]
	}
	return op
}

// lnLong are ln's long options whose words the hint must know: -s, -t and
// -S by their long names.
var lnLong = []string{"symbolic", "target-directory", "suffix"}

// lnLongFlag resolves a long option word (without `--`, with any `=value`)
// to the option it names. getopt_long, which ln follows, accepts any
// unambiguous prefix: `--tar` is --target-directory and `--suff` is
// --suffix, while `--s` names neither and is an error. The exact name wins;
// ok is false for no match or more than one. has says the word carried `=`,
// even with nothing after it (`--suffix=`): an empty value is still a value,
// not a request for the next word.
func lnLongFlag(a string) (name, val string, has, ok bool) {
	word, val, has := strings.Cut(a, "=")
	for _, o := range lnLong {
		if o == word {
			return word, val, has, true
		}
	}
	matches := 0
	for _, o := range lnLong {
		if strings.HasPrefix(o, word) {
			name, matches = o, matches+1
		}
	}
	return name, val, has, matches == 1
}

// lnFlag reads one flag word of ln: sym for -s or --symbolic (in a cluster
// or not), target for -t or --target-directory, takesNext when the next word
// is this flag's value (-t or -S with nothing joined to it). -t takes its
// directory as the rest of the word (-t/nope/sub, -st/nope/sub) or the next
// word, and a long option may be abbreviated (--tar). A short option that
// takes a value ends the word: in `-S .bak` the suffix is the next word, and
// a `t` after it is not -t.
func lnFlag(a, next string) (sym bool, target string, takesNext bool) {
	if strings.HasPrefix(a, "--") {
		name, val, has, ok := lnLongFlag(a[2:])
		if !ok {
			return false, "", false
		}
		if name == "symbolic" {
			return true, "", false
		}
		if has {
			if name == "target-directory" {
				return false, val, false
			}
			return false, "", false
		}
		if name == "target-directory" {
			return false, next, true
		}
		return false, "", true
	}
	for i := 1; i < len(a); i++ {
		switch a[i] {
		case 's':
			sym = true
		case 't':
			if rest := a[i+1:]; rest != "" {
				return sym, rest, false
			}
			return sym, next, true
		case 'S':
			// The suffix: the rest of this word, or the next one.
			return sym, "", i+1 == len(a)
		}
	}
	return sym, "", false
}

// How a flag word takes its value, when it takes one.
const (
	noValue = iota
	valueNext
	valueJoined
	// valueFilePath is a value that is a path the program opens: grep's and
	// sed's -f/--file pattern file, awk's -f program file.
	valueFilePath
)

// longValueFlags are the long options whose next word (or the text after =)
// is a value, not a path. grep's context count, match limit, device action and
// directory action are here with the ones awk and sed take.
var longValueFlags = map[string]bool{
	"after-context": true, "before-context": true, "context": true,
	"max-count": true, "devices": true, "directories": true,
	"assign": true, "field-separator": true,
}

// longTextFlags are the long options whose next word (or the text after =) is
// program text: grep's pattern, sed's script. --file is different: it names a
// file the program opens, so its word is a path too (longPathFlags).
var longTextFlags = map[string]bool{
	"regexp": true, "expression": true,
}

// longPathFlags are the long options naming a file the program opens for its
// program text: grep's and sed's --file. The word is checked as a path and
// counts as program text given.
var longPathFlags = map[string]bool{"file": true}

// flagKind reports how a flag word takes its value, when it takes one, and
// whether that value is program text. Short flags may be clustered and carry
// the value joined: -e, -iA take the next word, -e/x/p, -A2 and -iA2 carry it,
// and -d does for grep's directory action. A flag after a value letter in the
// cluster (rare: -Ai) is not looked at.
func flagKind(a string) (kind int, text bool) {
	if !strings.HasPrefix(a, "-") || a == "-" || a == "--" {
		return noValue, false
	}
	if strings.HasPrefix(a, "--") {
		name, _, joined := strings.Cut(a[2:], "=")
		kind = valueNext
		if joined {
			kind = valueJoined
		}
		switch {
		case longPathFlags[name]:
			// --file FILE names a file the program opens; joined
			// (--file=FILE) it is inside the word, the same limit as
			// -fFILE.
			if joined {
				return valueJoined, true
			}
			return valueFilePath, true
		case longTextFlags[name]:
			return kind, true
		case longValueFlags[name]:
			return kind, false
		}
	}
	switch a {
	case "-e":
		return valueNext, true
	case "-f":
		// The pattern or script file: a path the program opens.
		return valueFilePath, true
	case "-v", "-F":
		return valueNext, false
	}
	if len(a) > 2 {
		switch a[1] {
		case 'e', 'f':
			return valueJoined, true
		case 'v', 'F':
			// The value is joined to the flag: -vn=1, -F:.
			return valueJoined, false
		}
	}
	for i := 1; i < len(a); i++ {
		if strings.ContainsRune("ABCmDd", rune(a[i])) {
			if i == len(a)-1 {
				return valueNext, false
			}
			return valueJoined, false
		}
	}
	return noValue, false
}

// opensArgs reports whether a program given a path as an argument would open
// it, which is when an unjoined member's path must be explained before it runs.
// Builtins are left to the shell itself, and string-only programs never touch
// the file.
func opensArgs(name string) bool {
	if isBuiltin(name) {
		return false
	}
	return !stringOnlyNames[filepath.Base(name)]
}

// knownTerm reports the terminal type to give a command on the member rooted
// at point. The user's TERM is kept when the member knows it, else the first
// of fallbackTerms it knows is used, and when it knows none the user's TERM is
// left alone. A member without the user's entry (an old system, tmux-256color)
// would otherwise refuse to run a full-screen program (design: Terminals).
func knownTerm(term, point string) (string, bool) {
	if term == "" || hasTerminfo(point, term) {
		return "", false
	}
	for _, alt := range fallbackTerms {
		if hasTerminfo(point, alt) {
			return alt, true
		}
	}
	return "", false
}

// fallbackTerms are terminal types nearly every system knows, most capable
// first.
var fallbackTerms = []string{"xterm-256color", "xterm", "vt100", "ansi", "dumb"}

// hasTerminfo reports whether the member rooted at point has a terminfo entry
// for term, in the directories ncurses and termcap read.
func hasTerminfo(point, term string) bool {
	if term == "" {
		return false
	}
	for _, dir := range []string{"/usr/share/terminfo", "/usr/lib/terminfo", "/lib/terminfo", "/etc/terminfo"} {
		// Both layouts exist: one directory named by the first letter, and
		// the older hashed one named by the first byte in hex.
		for _, sub := range []string{string(term[0]), fmt.Sprintf("%x", term[0])} {
			if _, err := os.Lstat(filepath.Join(point, dir, sub, term)); err == nil {
				return true
			}
		}
	}
	return false
}
