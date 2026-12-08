package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadNetworkByNameFileNameAndPath(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("BSSH_CONFIG_DIR", dir)
	file := filepath.Join(dir, "home.net")
	if err := os.WriteFile(file, []byte("alpha local\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, arg := range []string{"home", "home.net", file} {
		n, err := loadNetwork(arg)
		if err != nil || len(n.Machines) != 1 {
			t.Errorf("loadNetwork(%q) = %v, %v", arg, n, err)
		}
	}
	if _, err := loadNetwork("hmoe"); err == nil || !strings.Contains(err.Error(), "known networks: home") {
		t.Errorf("unknown name: %v; want the known networks listed", err)
	}
}
