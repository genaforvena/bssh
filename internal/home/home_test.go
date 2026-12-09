package home

import (
	"os/user"
	"testing"
)

func TestDir(t *testing.T) {
	t.Setenv("HOME", "/some/home")
	if dir, err := Dir(); err != nil || dir != "/some/home" {
		t.Errorf("Dir with HOME = %q, %v; want /some/home", dir, err)
	}

	// An empty environment (a unit or cron job): the account database answers.
	t.Setenv("HOME", "")
	u, err := user.Current()
	if err != nil {
		t.Skipf("no account database: %v", err)
	}
	if u.HomeDir == "" {
		t.Skip("the account has no home directory")
	}
	if dir, err := Dir(); err != nil || dir != u.HomeDir {
		t.Errorf("Dir without HOME = %q, %v; want %q", dir, err, u.HomeDir)
	}
}
