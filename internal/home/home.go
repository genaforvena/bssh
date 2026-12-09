// Package home finds the current user's home directory.
package home

import (
	"os"
	"os/user"
)

// Dir is the user's home: $HOME, else the account database. A systemd unit or
// cron job may run with an empty environment, and bssh must still find its
// config and state there (row 9.3).
func Dir() (string, error) {
	if dir := os.Getenv("HOME"); dir != "" {
		return dir, nil
	}
	u, err := user.Current()
	if err != nil {
		return "", err
	}
	return u.HomeDir, nil
}
