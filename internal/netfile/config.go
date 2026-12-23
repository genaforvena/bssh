package netfile

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/genaforvena/bssh/internal/home"
)

// Ext is the network file extension. A network's name is its file name without it.
const Ext = ".net"

// ConfigDir is where network files live when a command names no path: the bssh
// directory under the user's config home ($BSSH_CONFIG_DIR overrides it; else
// $XDG_CONFIG_HOME, else ~/.config, with ~ from the account database when HOME
// is unset). A bare network name, "home" or "home.net", is looked up there.
//
// A leading ~ or ~/ in BSSH_CONFIG_DIR is expanded to the home directory, as a
// shell would: the docs write BSSH_CONFIG_DIR=~/bssh-test, and a quoted value
// reaches bssh unexpanded.
func ConfigDir() (string, error) {
	if dir := os.Getenv("BSSH_CONFIG_DIR"); dir != "" {
		return expandTilde(dir)
	}
	return DefaultConfigDir()
}

// expandTilde replaces a leading ~ or ~/ in path with the home directory.
func expandTilde(path string) (string, error) {
	if path != "~" && !strings.HasPrefix(path, "~/") {
		return path, nil
	}
	dir, err := home.Dir()
	if err != nil {
		return "", err
	}
	if path == "~" {
		return dir, nil
	}
	return filepath.Join(dir, path[2:]), nil
}

// DefaultConfigDir is where network files live when BSSH_CONFIG_DIR is unset:
// bssh under $XDG_CONFIG_HOME, else ~/.config. It is what a command writes to
// when nobody overrides it, which is what a refusal must protect.
func DefaultConfigDir() (string, error) {
	base := os.Getenv("XDG_CONFIG_HOME")
	if base == "" {
		dir, err := home.Dir()
		if err != nil {
			return "", err
		}
		base = filepath.Join(dir, ".config")
	}
	return filepath.Join(base, "bssh"), nil
}

// Find resolves a network argument to the path of an existing network file. An
// argument with a path separator is used as given (Ext is appended when it has
// no extension). A bare name is looked up in dir, as name or name.net.
//
// Only a regular file is a network: a directory that happens to match (".", "..",
// or a name shared with a subdirectory) is skipped as if it were absent, so the
// caller's "no network" error can name the known networks instead of surfacing
// "read DIR: is a directory" later.
func Find(dir, arg string) (string, error) {
	regular := func(path string) bool {
		info, err := os.Stat(path)
		return err == nil && info.Mode().IsRegular()
	}
	if strings.ContainsRune(arg, '/') {
		path := arg
		if filepath.Ext(path) == "" {
			path += Ext
		}
		if !regular(path) {
			return "", &os.PathError{Op: "open", Path: path, Err: os.ErrNotExist}
		}
		return path, nil
	}
	var candidates []string
	if filepath.Ext(arg) == Ext {
		candidates = []string{arg}
	} else {
		candidates = []string{arg + Ext, arg}
	}
	for _, name := range candidates {
		path := filepath.Join(dir, name)
		if regular(path) {
			return path, nil
		}
	}
	return "", &os.PathError{Op: "open", Path: filepath.Join(dir, candidates[0]), Err: os.ErrNotExist}
}

// List returns the path of every network file in dir, sorted by name. A missing
// directory has no networks.
func List(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var paths []string
	for _, e := range entries {
		if e.IsDir() || filepath.Ext(e.Name()) != Ext {
			continue
		}
		paths = append(paths, filepath.Join(dir, e.Name()))
	}
	sort.Strings(paths)
	return paths, nil
}

// NearName is the one name in names whose name is a small edit away from name
// (a dropped, added or wrong letter: `alpa` for `alpha`), or the empty string.
// Only one candidate is named: with two the guess would be as likely wrong as
// right, and the caller lists the names anyway. A name that is itself in names
// is no typo and gives the empty string.
func NearName(name string, names []string) string {
	best, bestDist, tie := "", 0, false
	for _, other := range names {
		if other == name {
			return ""
		}
		d := EditDistance(name, other)
		// One edit is a typo; a second is only plausible in a long name
		// (`alpa` for `alpha` is one). Short names get one edit
		// only: `delta` is two edits from `beta` and is no typo of it.
		bound := 1
		if len(other) >= 6 {
			bound = 2
		}
		if d == 0 || d > bound {
			continue
		}
		switch {
		case best == "" || d < bestDist:
			best, bestDist, tie = other, d, false
		case d == bestDist:
			tie = true
		}
	}
	if tie {
		return ""
	}
	return best
}

// EditDistance is the number of single-letter insertions, deletions,
// substitutions and adjacent swaps that turn a into b (Levenshtein with a
// swap counted once, two rows plus the one before them). A swap is one typo,
// not two: `shwo` for `show` (#1139) and `alhpa` for `alpha`.
func EditDistance(a, b string) int {
	prev2 := make([]int, len(b)+1)
	prev := make([]int, len(b)+1)
	cur := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
			if i > 1 && j > 1 && a[i-1] == b[j-2] && a[i-2] == b[j-1] {
				cur[j] = min(cur[j], prev2[j-2]+1)
			}
		}
		prev2, prev, cur = prev, cur, prev2
	}
	return prev[len(b)]
}

// New creates the network file for name in dir and returns its path. It
// refuses to replace an existing one, so a mistyped name cannot lose a network.
func New(dir, name string) (string, error) {
	if err := CheckName(name); err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return "", err
	}
	path := filepath.Join(dir, name+Ext)
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return "", err
	}
	if err := f.Close(); err != nil {
		return "", err
	}
	return path, nil
}

// Append adds one machine line to the network file at path, keeping the order
// of the file. It refuses a name the network already has, a destination that
// would confuse the parser (user@host, host, local, host light, or adb:SERIAL),
// and a destination that is another member's name (an SSH destination is a
// host, so `bssh add demo other me` would add a second member reached at the
// host "me" while `me` already means this machine), and leaves the file
// unchanged on any error.
func Append(path, name, dest string) error {
	if err := CheckName(name); err != nil {
		return err
	}
	fields := strings.Fields(dest)
	if len(fields) == 0 || len(fields) > 2 || (len(fields) == 2 && fields[1] != "light") {
		return fmt.Errorf("%q is not a destination: use user@host, host, local, host light, or adb:SERIAL", dest)
	}
	m, err := member(name, fields[0])
	if err != nil {
		return err
	}
	if len(fields) == 2 {
		if m.Local() {
			return fmt.Errorf("%s is this machine; it cannot be light", name)
		}
		m.Kind = Light
	}
	line := name + " " + fields[0]
	if m.Light() && !strings.HasPrefix(fields[0], "adb:") {
		line += " light"
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	// An empty network is valid for editing: it is what New creates.
	n, err := Parse(path, string(data))
	if err != nil && len(data) != 0 {
		return err
	}
	if n != nil {
		if err := checkAppendMember(n, name, fields[0]); err != nil {
			return err
		}
	}
	if len(data) > 0 && data[len(data)-1] != '\n' {
		data = append(data, '\n')
	}
	data = append(data, line+"\n"...)
	// The path is the user's own network file (from Find or New), name is one
	// validated path element, and dest has no whitespace beyond one 'light':
	// no traversal.
	return os.WriteFile(path, data, 0o600) //nolint:gosec // G703: see above
}

// checkAppendMember refuses a name the network already has, and a destination
// that is another member's name: an SSH destination is a host, so `add demo
// other me` would add a second member reached at the host "me" while `me`
// already means this machine (#1341). "local" is exempt: it always means this
// machine, even when a member is literally named local (#1350).
func checkAppendMember(n *Network, name, dest string) error {
	for _, other := range n.Machines {
		if other.Name == name {
			return fmt.Errorf("%s already has a machine %s", n.Name, name)
		}
		if other.Name == dest && dest != "local" {
			return fmt.Errorf("%q is a member of %s, not an SSH destination: to reach the machine %s already names, use its destination (%s), or write `%s local` for this machine",
				dest, n.Name, other.Name, other.Host, name)
		}
	}
	return nil
}

// Remove takes the machine named name out of the network file at path, keeping
// every other line (comments, order, a last line without a newline) as it was.
// An unknown name is an error that lists the machines the network has, and the
// file is unchanged on any error.
func Remove(path, name string) error {
	if err := CheckName(name); err != nil {
		return err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	n, err := Parse(path, string(data))
	if err != nil {
		return err
	}
	found := false
	var names []string
	for _, m := range n.Machines {
		names = append(names, m.Name)
		if m.Name == name {
			found = true
		}
	}
	if !found {
		return fmt.Errorf("%s has no machine %s; it has: %s", n.Name, name, strings.Join(names, " "))
	}
	lines := strings.Split(string(data), "\n")
	kept := lines[:0]
	for _, line := range lines {
		fields := strings.Fields(line)
		// Parse reads a line as a machine line when it has fields and is not a
		// comment; the first field is the machine's name.
		if len(fields) > 0 && !strings.HasPrefix(line, "#") && fields[0] == name {
			continue
		}
		kept = append(kept, line)
	}
	// The path is the user's own network file (from Find or New): no traversal.
	return os.WriteFile(path, []byte(strings.Join(kept, "\n")), 0o600) //nolint:gosec // G703: see Append
}
