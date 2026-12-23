package session

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"mvdan.cc/sh/v3/interp"
)

// offlineError is what a path under a member that was left out fails with,
// at once: the session never waits on a machine it could not reach (design:
// Daily use, acceptance row 9.1). why is the reason when one is known (a mount
// that never appeared says why); empty when the member simply did not answer.
// note is extra state of the point itself (a leftover directory at /<name>),
// so the line about the member also says what a path there really serves.
type offlineError struct{ name, why, note, path, net string }

func (e offlineError) Error() string {
	msg := e.member()
	if e.note != "" {
		msg += "; " + e.note
	}
	return msg
}

// member is the member's state alone: "alpha is offline" and, when known,
// why (a mount that never appeared).
func (e offlineError) member() string {
	msg := e.name + " is offline"
	if e.why != "" {
		msg += " (" + e.why + ")"
	}
	return msg
}

// brief is the member's state for a line that already names a program: the
// long note the point carries (a leftover's entries, why a session cannot
// mount, what to decide) is left to cd and the start of a shell, where it is
// the whole line. Here it is one sentence saying /<name> is not the member's
// tree and where to look instead: a command with several operands is
// refused as a whole (the others are never run), and a reader must not take
// the missing output for an empty directory (DM #1291).
func (e offlineError) brief() string {
	msg := e.member()
	if e.note != "" {
		msg += "; /" + e.name + " is a leftover directory, not " + e.name + "'s mount: look at it from a plain shell on the driver, outside bssh"
	}
	return msg
}

// briefError is an offlineError as a failed redirect prints it: the shell's
// own "cannot create FILE" line already names the path, so the long point
// note (entries, what to decide) is left to cd and the start of a shell,
// where it is the whole line (usage class 8d98410f: a redirect into a
// leftover printed the paragraph, while a program touching it got one
// sentence).
type briefError struct{ offlineError }

func (e briefError) Error() string { return e.brief() }

// PathReason: cd prints this instead of dash's "can't cd to PATH", which it
// uses for every OS failure. The path is quoted and the state explained, as
// the not-joined line does: `cd /other` said only `other is offline`, so a
// reader could not tell why it differs from `cd /me`'s join line, or whether
// join would help (DM #1333). It would not: a member that does not answer
// cannot be joined.
func (e offlineError) PathReason() error {
	if e.path == "" || e.net == "" {
		return e
	}
	return fmt.Errorf("%s: %s (it does not answer now, so join cannot help yet; bssh show %s lists its state)",
		e.path, e.Error(), e.net)
}

// notHereError is a path under a machine whose /<name> entry is not here
// (join has not run, or stopped half way). A plain stat says only "No such
// file or directory", so `cd /me` -- the very command the `no command` hint
// names as the fix -- said nothing about join (#1032). It is returned only
// for a path whose /<name> is not a real directory of the host, and never for
// an offline or light member: those have their own line, and a light member
// takes its mount on first use.
type notHereError struct{ name, net, path string }

func (e *notHereError) Error() string {
	return e.name + " is a machine of " + e.net + ", but /" + e.name + " is not here"
}

// PathReason: cd prints this instead of dash's "can't cd to PATH", leading
// with the ordinary error for the path and then the join that fixes it, as
// the `no command` hint for a member's name already does.
func (e *notHereError) PathReason() error {
	// The state comes first, as a member that does not answer says `is
	// offline` first: `cd /other` on a member nobody joined said only
	// `other is offline` (dash's line for the missing directory), so a
	// reader could not tell a sleeping machine from an un-joined one, or
	// which command fixes it (DM #1333).
	return fmt.Errorf("%s: No such file or directory (%s is not joined: /%s is not here, so run `%s`%s first, then `cd /%s` runs commands there)",
		e.path, e.name, e.name, JoinHint(e.net), JoinNote(), e.name)
}

// notHereMember returns the machine a path is under when /<name> is not here
// in this session: the member is known and answers, join has not made its
// entry (or stopped half way), and nothing is mounted at the point. The same
// conditions as the `no command` hint for a member's name (#1032), so the
// hint and `cd /<name>` agree. A directory of the host carrying the name
// (/home, /tmp) is not the member's tree and is not this either: the caller
// asks only after the path itself failed to exist or was not a mount.
func (s *session) notHereMember(p string) *notHereError {
	if !filepath.IsAbs(p) {
		return nil
	}
	p = filepath.Clean(p)
	rest, ok := strings.CutPrefix(p, "/")
	if !ok {
		return nil
	}
	want, _, _ := strings.Cut(rest, "/")
	for _, m := range s.net.Machines {
		if m.Name != want {
			continue
		}
		if s.offline[m.Name] || m.Light() || s.memberMounted(m) {
			return nil
		}
		// A directory of the host with the member's name (/tmp, /home) is an
		// ordinary path, not the member's tree: the stat found it, so it is
		// not missing, and cd there is cd into the host directory.
		if info, err := os.Stat("/" + m.Name); err == nil && info.IsDir() {
			return nil
		}
		return &notHereError{name: m.Name, net: s.net.Name, path: p}
	}
	return nil
}

// offlineMember returns the member a path is under when that member was left
// out of this session, else nil. It prints nothing: every path handler calls
// it, so a notice here repeats once per handler (open, stat, readdir) and
// buries the command's own error. The member is named once by whoever prints
// the failure: nameOffline at the start of an interactive shell, or the exec
// hint and the lazy mount, which say "bssh: <program>: <member> is offline".
func (s *session) offlineMember(p string) *offlineError {
	if len(s.offline) == 0 {
		return nil
	}
	if !filepath.IsAbs(p) {
		// Without a directory a relative path cannot be placed under a
		// member, and the shell itself reports the missing directory.
		if dir, err := os.Getwd(); err == nil {
			p = filepath.Join(dir, p)
		}
	}
	p = filepath.Clean(p)
	for _, m := range s.net.Machines {
		if !s.offline[m.Name] {
			continue
		}
		point := "/" + m.Name
		if p == point || len(p) > len(point) && p[:len(point)+1] == point+"/" {
			return &offlineError{name: m.Name, why: s.offlineWhy[m.Name], note: leftoverAt(m.Name, true), path: p, net: s.net.Name}
		}
	}
	return nil
}

// noteOffline names an offline member once, from the one place that prints
// its failure: nameOffline at the start of an interactive shell, the exec
// hint for a program or argument under it, or the lazy mount for a light
// member. offlineMember only reports the member, so a path touched by several
// handlers is not named several times.
//
// The line is the member's state only: a leftover directory at /<name> is
// named when a path there is actually touched (offlineMember's note, and the
// member hint), not at the start of every run. `bssh home </dev/null` is an
// empty script, and docs/daily-use.md promises it one offline line, not a
// paragraph about /<name> it never reads (DM #1270).
//
// The shell runs background jobs concurrently, so two touches of one member
// can arrive at once: the map and the line are written under notedMu.
func (s *session) noteOffline(name string) {
	s.notedMu.Lock()
	defer s.notedMu.Unlock()
	if s.noted == nil {
		s.noted = map[string]bool{}
	}
	if s.noted[name] {
		return
	}
	s.noted[name] = true
	why := ""
	if w := s.offlineWhy[name]; w != "" {
		why = " (" + w + ")"
	}
	fmt.Fprintf(s.opts.Err, "bssh: %s is offline%s\n", name, why)
}

// nameOffline names every offline member, once, in network order. An
// interactive shell started with no command and no script touches nothing by
// itself, so without this it would open with a sleeping member and say
// nothing at all (rows 4.5 and 9.1: never silent). A COMMAND or SCRIPT run
// keeps the lazy notice of noteOffline.
func (s *session) nameOffline() {
	for _, m := range s.net.Machines {
		if s.offline[m.Name] {
			s.noteOffline(m.Name)
		}
	}
}

// applySkip leaves the members of BSSH_SKIP out of the session as if they
// were offline: no mount, no dial, and paths under them fail with "<member>
// is offline" (row 10.4). Like any offline member it is named only when
// touched, or at the start of a bare shell (nameOffline) -- never on a
// command that does not mention it, and never as if it were known offline
// when it was only skipped (#434). A name that is not a member is reported
// at once, with the network's name and what to type, rather than silently
// dropped. This is set by software that has no business on a phone or router
// (docs/design.md, Light members).
func (s *session) applySkip() {
	skipped, unknown := s.net.ApplySkip(s.opts.Skip)
	for _, name := range skipped {
		s.offline[name] = true
	}
	// Once per run, though Run applies the list both before and after the
	// start probe (#845: the line printed twice on one command).
	if s.said == nil {
		s.said = map[string]bool{}
	}
	for _, name := range unknown {
		if s.said[name] {
			continue
		}
		s.said[name] = true
		fmt.Fprintf(s.opts.Err,
			"bssh: BSSH_SKIP names %s, which is not a machine of %s: it is skipped; bssh show %s lists them, and unset BSSH_SKIP (env -u BSSH_SKIP) to stop skipping\n",
			name, s.net.Name, s.net.Name)
	}
}

// offlineHandlers are the runner options that make a path under an offline
// member fail at once with "<member> is offline", for every way the shell
// touches a path: redirections, `cd`, test -e/-d/-f, globbing and `[ -x ]`.
// Without them the path is an empty directory (nothing was mounted there) or
// a hang on a mount point the kernel still holds.
//
// A path under a name that is no machine of the network says so in the same
// places (#725): "No such file or directory" for /nosuchmachine/etc reads as
// a missing file, and `echo x > /nope/x` even says "Directory nonexistent"
// about a directory that does not exist on any machine.
func (s *session) offlineHandlers() []interp.RunnerOption {
	nextOpen := interp.DefaultOpenHandler()
	nextReadDir := interp.DefaultReadDirHandler2()
	nextStat := interp.DefaultStatHandler()
	nextAccess := interp.DefaultAccessHandler()
	// openError words a failed open of a path under no machine, else a path
	// under a member whose /<name> entry is not here, else nil.
	openError := func(path string) error {
		if unk := s.unknownMember(path); unk != nil {
			return &os.PathError{Op: "open", Path: path, Err: unk}
		}
		if nh := s.notHereMember(path); nh != nil {
			return &os.PathError{Op: "open", Path: path, Err: nh}
		}
		return nil
	}
	return []interp.RunnerOption{
		interp.OpenHandler(func(ctx context.Context, path string, flag int, perm os.FileMode) (io.ReadWriteCloser, error) {
			if err := openError(path); err != nil {
				return nil, err
			}
			if off := s.offlineMember(path); off != nil {
				// A redirect prints the open's error itself, with the
				// shell's "cannot create FILE" verb: it gets the brief
				// member line, not the whole point note.
				return nil, &os.PathError{Op: "open", Path: path, Err: briefError{*off}}
			}
			if err := s.lazyAt(path); err != nil {
				return nil, &os.PathError{Op: "open", Path: path, Err: err}
			}
			return nextOpen(ctx, path, flag, perm)
		}),
		// The open handler's own messages for an offline member, a lazy
		// mount or a path under no machine are printed as given: dash's
		// "cannot open FILE: ..." wording is for OS errors, not for these.
		interp.OfflinePathError(func(pe *os.PathError) bool {
			if _, unk := errors.AsType[*unknownMachineError](pe.Err); unk {
				return true
			}
			return strings.Contains(pe.Err.Error(), " is offline")
		}),
		interp.ReadDirHandler2(func(ctx context.Context, path string) ([]fs.DirEntry, error) {
			if err := openError(path); err != nil {
				return nil, err
			}
			if err := s.offlineMember(path); err != nil {
				return nil, err
			}
			if err := s.lazyAt(path); err != nil {
				return nil, err
			}
			return nextReadDir(ctx, path)
		}),
		interp.StatHandler(func(ctx context.Context, name string, followSymlinks bool) (fs.FileInfo, error) {
			if err := openError(name); err != nil {
				return nil, err
			}
			if err := s.offlineMember(name); err != nil {
				return nil, err
			}
			if err := s.lazyAt(name); err != nil {
				return nil, err
			}
			info, err := nextStat(ctx, name, followSymlinks)
			// A member whose /<name> is not here is an ordinary missing
			// directory to stat: cd, `test -d` and `[ -x ]` on it would say
			// only "No such file or directory" and never name join (#1032).
			// A mounted one, a light one and an offline one are not this:
			// the first is there, the second takes its mount, and the third
			// has its own line above.
			if err != nil && errors.Is(err, fs.ErrNotExist) {
				if nh := s.notHereMember(name); nh != nil {
					return nil, &os.PathError{Op: "stat", Path: name, Err: nh}
				}
				if unk := s.bareUnknownMember(name); unk != nil {
					return nil, &os.PathError{Op: "stat", Path: name, Err: unk}
				}
			}
			return info, err
		}),
		interp.AccessHandler(func(ctx context.Context, path string, mode interp.AccessMode) error {
			if err := openError(path); err != nil {
				return err
			}
			if err := s.offlineMember(path); err != nil {
				return err
			}
			if err := s.lazyAt(path); err != nil {
				return err
			}
			return nextAccess(ctx, path, mode)
		}),
	}
}

// offlineHint is the member's offline message when a program or argument is
// under an offline member, else the empty string: the shell's own "no such
// file" would blame the path, not the sleeping machine. It is the brief line,
// not the point's whole note: this prefails a command that is refused as a
// whole, so the line stays short and the caller says the rest did not run.
func (s *session) offlineHint(args ...string) string {
	for _, a := range args {
		if off := s.offlineMember(a); off != nil {
			return off.brief()
		}
	}
	return ""
}
