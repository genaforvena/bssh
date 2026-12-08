// Package netfile reads a network file: the machines of a bssh network, how to
// reach each one over SSH, and the order used for lookup.
//
// One machine per line, in lookup order:
//
//	name host        reachable as an SSH destination such as user@host or an alias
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

// Machine is one member of a network.
type Machine struct {
	Name string
	// Host is the SSH destination, or empty for the local machine.
	Host string
}

// Local reports whether this machine is the one bssh runs on.
func (m Machine) Local() bool { return m.Host == "" }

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
		if len(fields) != 2 {
			return nil, fmt.Errorf("%s:%d: want Name host, got %q", path, i+1, line)
		}
		name, host := fields[0], fields[1]
		if err := CheckName(name); err != nil {
			return nil, fmt.Errorf("%s:%d: %w", path, i+1, err)
		}
		if seen[name] {
			return nil, fmt.Errorf("%s:%d: %s is listed twice", path, i+1, name)
		}
		seen[name] = true
		if host == "local" {
			host = ""
		}
		n.Machines = append(n.Machines, Machine{Name: name, Host: host})
	}
	if len(n.Machines) == 0 {
		return nil, fmt.Errorf("%s: no machines", path)
	}
	return n, nil
}

// CheckName reports whether name can be a machine name. It becomes a directory
// in /, is embedded in paths, and is spliced into shell scripts by join, so it
// must be one plain path element of letters, digits, '.', '_' or '-'.
func CheckName(name string) error {
	switch {
	case name == "":
		return fmt.Errorf("empty machine name")
	case name == "." || name == "..":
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
