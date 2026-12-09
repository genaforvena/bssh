// Package netfile reads a network file: the machines of a bssh network, how to
// reach each one, and the order used for lookup.
//
// One machine per line, in lookup order:
//
//	name host        reachable as an SSH destination such as user@host or an alias
//	name host light  a light member: reached but never joined, its files read-only
//	name adb:SERIAL  a phone or other device reached through adb, light
//	name local       the machine you type on; it gets no SSH command
//
// Blank lines and # comments are ignored.
package netfile

import (
	"fmt"
	"os"
	"strings"
	"unicode"
)

// Kind is how a member is reached.
type Kind int

const (
	// Local is the machine bssh runs on: no SSH command.
	Local Kind = iota
	// SSH is a machine reached over ssh: joined, and mounted read-write.
	SSH
	// Light is a member that is never joined and is mounted read-only, over
	// ssh when it has sftp or plain shell, else through adb.
	Light
)

// String is the word the network file and `bssh show` use for the kind.
func (k Kind) String() string {
	switch k {
	case Local:
		return "local"
	case Light:
		return "light"
	}
	return "ssh"
}

// Machine is one member of a network.
type Machine struct {
	Name string
	// Host is the destination as the network file writes it: the SSH
	// destination, adb:SERIAL, or local.
	Host string
	// Kind is how it is reached; an adb host is Light.
	Kind Kind
	// ADB is the device serial when Host is adb:SERIAL, else empty.
	ADB string
}

// Local reports whether this machine is the one bssh runs on.
func (m Machine) Local() bool { return m.Kind == Local }

// Light reports whether this member is never joined and mounted read-only.
func (m Machine) Light() bool { return m.Kind == Light }

// SSHDest is the SSH destination of a member reached over ssh, else empty.
func (m Machine) SSHDest() string {
	if m.Kind == Local || m.ADB != "" {
		return ""
	}
	return m.Host
}

// Network is a parsed network file.
type Network struct {
	Name     string
	Machines []Machine
}

// Load reads and parses the network file at path.
func Load(path string) (*Network, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return Parse(path, string(data))
}

// Parse parses a network file. path is only used in error messages.
func Parse(path, text string) (*Network, error) {
	netName := strings.TrimSuffix(baseName(path), ".net")
	n := &Network{Name: netName}
	seen := map[string]bool{}
	for i, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) != 2 && len(fields) != 3 {
			return nil, fmt.Errorf("%s:%d: want Name host [light], got %q", path, i+1, line)
		}
		name, dest := fields[0], fields[1]
		if err := CheckName(name); err != nil {
			return nil, fmt.Errorf("%s:%d: %w", path, i+1, err)
		}
		if seen[name] {
			return nil, fmt.Errorf("%s:%d: %s is listed twice", path, i+1, name)
		}
		seen[name] = true
		m, err := member(name, dest)
		if err != nil {
			return nil, fmt.Errorf("%s:%d: %w", path, i+1, err)
		}
		if len(fields) == 3 {
			if fields[2] != "light" {
				return nil, fmt.Errorf("%s:%d: unexpected %q after %s; the only word there is light", path, i+1, fields[2], dest)
			}
			if m.Local() {
				return nil, fmt.Errorf("%s:%d: %s is this machine; it cannot be light", path, i+1, name)
			}
			m.Kind = Light
		}
		n.Machines = append(n.Machines, m)
	}
	if len(n.Machines) == 0 {
		return nil, fmt.Errorf("%s: no machines", path)
	}
	return n, nil
}

// ApplySkip reads a BSSH_SKIP list ("name,name") against n. It returns the
// members named there, in network order, and the names that are not members of
// n, once each and in the order written. An empty list skips nothing. Skipping
// is how software with no business on a phone or router keeps away from it
// (docs/design.md, Light members).
func (n *Network) ApplySkip(list string) (skipped, unknown []string) {
	want := map[string]bool{}
	var order []string
	for _, f := range strings.Split(list, ",") {
		if f = strings.TrimSpace(f); f != "" && !want[f] {
			want[f] = true
			order = append(order, f)
		}
	}
	member := map[string]bool{}
	for _, m := range n.Machines {
		member[m.Name] = true
		if want[m.Name] {
			skipped = append(skipped, m.Name)
		}
	}
	for _, f := range order {
		if !member[f] {
			unknown = append(unknown, f)
		}
	}
	return skipped, unknown
}

// member builds the machine name reached at dest: local, an adb device, or an
// SSH destination. A destination is spliced into ssh's argv and a serial into
// adb's, so both are checked here rather than at the first failure.
func member(name, dest string) (Machine, error) {
	switch {
	case dest == "local":
		return Machine{Name: name, Host: dest, Kind: Local}, nil
	case strings.HasPrefix(dest, "adb:"):
		serial := strings.TrimPrefix(dest, "adb:")
		if err := CheckADBSerial(serial); err != nil {
			return Machine{}, err
		}
		return Machine{Name: name, Host: dest, Kind: Light, ADB: serial}, nil
	}
	if err := CheckHost(dest); err != nil {
		return Machine{}, err
	}
	return Machine{Name: name, Host: dest, Kind: SSH}, nil
}

// CheckHost reports whether host can be an SSH destination. It is handed to ssh
// as one argv element, so it must not be empty, look like an option, or carry
// whitespace that would split it into two fields of the network file.
func CheckHost(host string) error {
	if host == "" {
		return fmt.Errorf("empty destination")
	}
	if strings.HasPrefix(host, "-") {
		return fmt.Errorf("%q is not an SSH destination: it would be read as an option", host)
	}
	if strings.ContainsAny(host, " \t") {
		return fmt.Errorf("%q is not an SSH destination: it has whitespace", host)
	}
	return nil
}

// CheckADBSerial reports whether serial can name an adb device. It is one argv
// element to adb, so the same limits as a destination apply, and a device
// serial has no ':' of its own (adb takes a transport id that way).
func CheckADBSerial(serial string) error {
	if serial == "" {
		return fmt.Errorf("adb: with no serial: use adb:SERIAL, or see `adb devices`")
	}
	if err := CheckHost(serial); err != nil {
		return fmt.Errorf("adb serial %q: %w", serial, err)
	}
	if strings.Contains(serial, ":") {
		return fmt.Errorf("adb serial %q: a serial has no ':'", serial)
	}
	return nil
}

// CheckName reports whether name can be a machine name. It becomes a directory
// in /, is embedded in paths, and is spliced into shell scripts by join, so it
// must be one plain path element of letters, digits, '.', '_' or '-'.
func CheckName(name string) error {
	switch name {
	case "":
		return fmt.Errorf("empty machine name")
	case ".", "..":
		return fmt.Errorf("%q is not a machine name", name)
	}
	for _, r := range name {
		if r == '.' || r == '_' || r == '-' || unicode.IsLetter(r) || unicode.IsDigit(r) {
			continue
		}
		return fmt.Errorf("%q is not a machine name: use letters, digits, '.', '_' or '-'", name)
	}
	return nil
}

func baseName(path string) string {
	if i := strings.LastIndexByte(path, '/'); i >= 0 {
		return path[i+1:]
	}
	return path
}
