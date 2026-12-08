package netfile

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Ext is the network file extension. A network's name is its file name without it.
const Ext = ".net"

// ConfigDir is where network files live when a command names no path: the bssh
// directory under the user's config home ($BSSH_CONFIG_DIR overrides it). A bare
// network name, "home" or "home.net", is looked up there.
func ConfigDir() (string, error) {
	if dir := os.Getenv("BSSH_CONFIG_DIR"); dir != "" {
		return dir, nil
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "bssh"), nil
}

// Find resolves a network argument to the path of an existing network file. An
// argument with a path separator is used as given (Ext is appended when it has
// no extension). A bare name is looked up in dir, as name or name.net.
func Find(dir, arg string) (string, error) {
	if strings.ContainsRune(arg, '/') {
		path := arg
		if filepath.Ext(path) == "" {
			path += Ext
		}
		if _, err := os.Stat(path); err != nil {
			return "", err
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
		if _, err := os.Stat(path); err == nil {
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
