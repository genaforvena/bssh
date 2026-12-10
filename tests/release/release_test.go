//go:build linux

// Package release tests tools/release.sh against a local bare origin, with gh and go replaced by stubs.
package release

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const gh = `#!/bin/sh
d=$GH_STATE
case "$1 $2" in
"release view") case "$*" in *body*) cat "$d/body" 2>/dev/null ;; esac; [ -f "$d/body" ] ;;
"release create") : >"$d/body" ;;
"release upload") [ ! -f "$d/upload-fails" ] ;;
"release edit")
	while [ $# -gt 0 ]; do [ "$1" = --notes ] && printf '%s\n' "$2" >"$d/body"; shift; done ;;
esac
`

// a go that "builds" by creating the -o file
const goStub = `#!/bin/sh
while [ $# -gt 0 ]; do [ "$1" = -o ] && : >"$2"; shift; done
`

// cleanEnv drops the GIT_* variables a pre-commit hook exports: with them set, the temporary
// repository's git would work on the index of the repository being committed.
func cleanEnv() []string {
	var env []string
	for _, e := range os.Environ() {
		if !strings.HasPrefix(e, "GIT_") {
			env = append(env, e)
		}
	}
	return env
}

type plant struct {
	t    *testing.T
	root string
}

func newPlant(t *testing.T) plant {
	p := plant{t, t.TempDir()}
	for _, d := range []string{"work/tools", "gh", "stubs", "installed"} {
		must(t, os.MkdirAll(filepath.Join(p.root, d), 0o750))
	}
	script, err := os.ReadFile("../../tools/release.sh")
	must(t, err)
	must(t, os.WriteFile(filepath.Join(p.root, "work/tools/release.sh"), script, 0o755)) //nolint:gosec // stubs and the script must be executable
	must(t, os.WriteFile(filepath.Join(p.root, "stubs/gh"), []byte(gh), 0o755))          //nolint:gosec // stubs and the script must be executable
	must(t, os.WriteFile(filepath.Join(p.root, "stubs/go"), []byte(goStub), 0o755))      //nolint:gosec // stubs and the script must be executable
	p.git("", "init", "-q", "--bare", "../origin.git")
	p.git("", "init", "-q", "-b", "main")
	p.git("", "remote", "add", "origin", "../origin.git")
	return p
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func (p plant) git(date string, args ...string) string {
	p.t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@example.invalid", "-c", "core.hooksPath=/dev/null"}, args...)...)
	cmd.Dir = filepath.Join(p.root, "work")
	cmd.Env = cleanEnv()
	if date != "" {
		cmd.Env = append(cmd.Env, "GIT_COMMITTER_DATE="+date)
	}
	out, err := cmd.CombinedOutput()
	if err != nil {
		p.t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func (p plant) commit(date string) string {
	p.git(date, "commit", "-q", "--allow-empty", "-m", "c")
	p.git("", "push", "-q", "origin", "main")
	return p.git("", "rev-parse", "HEAD")
}

func (p plant) write(path, text string) {
	must(p.t, os.WriteFile(filepath.Join(p.root, path), []byte(text), 0o600))
}

func (p plant) run() (int, string) {
	cmd := exec.Command("/bin/sh", filepath.Join(p.root, "work/tools/release.sh"))
	cmd.Env = append(cleanEnv(),
		"PATH="+filepath.Join(p.root, "stubs")+":"+os.Getenv("PATH"),
		"GH_STATE="+filepath.Join(p.root, "gh"),
		"BSSH_INSTALL_DIR="+filepath.Join(p.root, "installed"))
	out, err := cmd.CombinedOutput()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return exit.ExitCode(), string(out)
	}
	must(p.t, err)
	return 0, string(out)
}

func TestAFailedUploadIsNotReportedAsCurrent(t *testing.T) {
	p := newPlant(t)
	sha := p.commit("")
	p.write("installed/.bssh.commit", sha+"\n")
	p.write("gh/upload-fails", "")
	if code, out := p.run(); code == 0 {
		t.Fatalf("upload failed but exit 0: %s", out)
	}
	if code, out := p.run(); code == 0 {
		t.Fatalf("tag moved, assets never uploaded, yet exit 0: %s", out)
	}
	must(t, os.Remove(filepath.Join(p.root, "gh/upload-fails")))
	if code, out := p.run(); code != 0 {
		t.Fatalf("recovery: exit %d: %s", code, out)
	}
	body, err := os.ReadFile(filepath.Join(p.root, "gh/body")) //nolint:gosec // test temp dir
	must(t, err)
	if !strings.Contains(string(body), sha) {
		t.Fatalf("notes do not name the commit: %s", body)
	}
}

func TestAReleaseLeftBehindMainForHoursIsRed(t *testing.T) {
	p := newPlant(t)
	released := p.commit("2026-01-01T00:00:00Z")
	p.commit("2026-01-02T00:00:00Z")
	p.write("installed/.bssh.commit", released+"\n")
	if code, out := p.run(); code != 2 || !strings.Contains(out, "behind") {
		t.Fatalf("want exit 2 naming the lag, got %d: %s", code, out)
	}
}
