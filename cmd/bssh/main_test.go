package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/genaforvena/bssh/internal/netfile"
	"github.com/genaforvena/bssh/internal/usage"
)

// networkFixture points BSSH_CONFIG_DIR at a temp directory holding
// home.net (alpha local) and returns the directory.
func networkFixture(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("BSSH_CONFIG_DIR", dir)
	if err := os.WriteFile(filepath.Join(dir, "home.net"), []byte("alpha local\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestLoadNetworkByNameFileNameAndPath(t *testing.T) {
	dir := networkFixture(t)
	file := filepath.Join(dir, "home.net")
	for _, arg := range []string{"home", "home.net", file} {
		n, err := loadNetwork(arg, nil)
		if err != nil || len(n.Machines) != 1 {
			t.Errorf("loadNetwork(%q, nil) = %v, %v", arg, n, err)
		}
	}
	// A network's own name is not a machine: `bssh home` opens the network.
	if _, err := loadNetwork("home", nil); err != nil {
		t.Errorf("a network name was read as a machine: %v", err)
	}
}

// TestLoadNetworkMemberInNetworkSlot: a member's name in the network slot names
// the network to use instead (#806): the file holds alpha, so `bssh alpha ls`
// reads as a typo in a network name unless the line says alpha is a member.
// (#915 the owner was told `bssh home CMD` for `bssh alpha ...`, but that runs
// on the driver, not alpha: the hint gives the form that reaches the member. DM
// #1147: `/<member>/CMD` failed for a bare CMD, since it is no path at
// /<member>, so the form is `cd /<member> && CMD`, which is what
// docs/daily-use.md documents.)
func TestLoadNetworkMemberInNetworkSlot(t *testing.T) {
	networkFixture(t)
	_, err := loadNetwork("alpha", nil)
	want := `alpha is a member of home, not a network: run on it with 'bssh home "cd /alpha && CMD"' (/alpha is its whole filesystem)`
	if err == nil || err.Error() != want {
		t.Errorf("member name in the network slot = %v; want %q", err, want)
	}
	// A /<member>/... path is the same mistake (#840: the owner ran
	// `bssh /router/uptime`, read the member path's hint "for router, use
	// /router/...", and got "no network"). The line now names the command
	// that works, with the whole path kept.
	_, err = loadNetwork("/alpha/etc/hostname", nil)
	want = "alpha is a member of home, not a network: run 'bssh home /alpha/etc/hostname'"
	if err == nil || err.Error() != want {
		t.Errorf("member path in the network slot = %v; want %q", err, want)
	}
}

// TestLoadNetworkUnknownMachine: typing a machine where the network goes
// (#892: `bssh nosuchmachine hostname`) said "no network nosuchmachine; known
// networks: home" with nothing about machines. #1008: the line led with the
// network reading and named a network the person never typed. #1051: it still
// led with "no network" though home existed, and the network list read as if a
// member were a network; #1053: a bare name that is no network is read as a
// machine, so the line leads with that reading and names the networks without
// saying a machine like router (a member of home that also has a router.net) is
// one.
func TestLoadNetworkUnknownMachine(t *testing.T) {
	dir := networkFixture(t)
	_, err := loadNetwork("hmoe", nil)
	if err == nil || !strings.Contains(err.Error(), "no machine hmoe in home (home has alpha") {
		t.Errorf("unknown name: %v; want the machine reading with home's machines", err)
	}
	// With one network the line names only it; a second network follows as a
	// network to open by name, and the machines named are still the first
	// network's (home sorts first).
	_, err = loadNetwork("nosuchmachine", nil)
	want := "no machine nosuchmachine in home (home has alpha; bssh show home lists them)"
	if err == nil || err.Error() != want {
		t.Errorf("unknown machine = %v; want %q", err, want)
	}
	if err := os.WriteFile(filepath.Join(dir, "lab.net"), []byte("box local\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err = loadNetwork("nosuchmachine", nil)
	want = "no machine nosuchmachine in home (home has alpha; bssh show home lists them); other networks: lab"
	if err == nil || err.Error() != want {
		t.Errorf("unknown machine with several networks = %v; want %q", err, want)
	}
}

// TestLoadNetworkDashWord: a dash-leading word in the network slot is a flag,
// not a network: `bssh -c 'echo hi'` was answered "no machine is named -c" (91
// runs), which never says that -c is ssh's flag and bssh wants the quoted line
// after the network.
func TestLoadNetworkDashWord(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("BSSH_CONFIG_DIR", dir)
	if err := os.WriteFile(filepath.Join(dir, "home.net"), []byte("alpha local\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ arg, want string }{
		{"-c", `no network -c (-c is not a network: bssh takes a network name first, and for a shell command line use bssh NETWORK 'sh -c "..."'; bssh's own flags come before the network, e.g. bssh --help, bssh --version); known networks: home`},
		// Only -c is a word sh takes: any other dash word is named as a
		// program with it, since `sh -x` would run a script named x (#1344).
		{"-x", `no network -x (-x is not a network: bssh takes a network name first, and for a shell command line use bssh NETWORK 'PROGRAM -x ...'; bssh's own flags come before the network, e.g. bssh --help, bssh --version); known networks: home`},
		// ssh's port forwarding flags: bssh has none, and sh has no -L either.
		// -R and -D are the same class (the after-network slot tests all
		// three), so a branch that dropped one of them fails here.
		{"-L", `no network -L (-L is not a network: bssh has no port forwarding, and -L is ssh's flag, not a shell's; bssh takes a network name first, and its own flags come before it: bssh --help); known networks: home`},
		{"-R", `no network -R (-R is not a network: bssh has no port forwarding, and -R is ssh's flag, not a shell's; bssh takes a network name first, and its own flags come before it: bssh --help); known networks: home`},
		{"-D", `no network -D (-D is not a network: bssh has no port forwarding, and -D is ssh's flag, not a shell's; bssh takes a network name first, and its own flags come before it: bssh --help); known networks: home`},
		// The spec attached is the same flag, and got the generic
		// "use bssh NETWORK 'PROGRAM ...'" line before.
		{"-L8080:localhost:80", `no network -L8080:localhost:80 (-L8080:localhost:80 is not a network: bssh has no port forwarding, and -L is ssh's flag, not a shell's; bssh takes a network name first, and its own flags come before it: bssh --help); known networks: home`},
		{"-R9000:localhost:22", `no network -R9000:localhost:22 (-R9000:localhost:22 is not a network: bssh has no port forwarding, and -R is ssh's flag, not a shell's; bssh takes a network name first, and its own flags come before it: bssh --help); known networks: home`},
		{"-D1080", `no network -D1080 (-D1080 is not a network: bssh has no port forwarding, and -D is ssh's flag, not a shell's; bssh takes a network name first, and its own flags come before it: bssh --help); known networks: home`},
	} {
		_, err := loadNetwork(tc.arg, nil)
		if err == nil || err.Error() != tc.want {
			t.Errorf("loadNetwork(%q) = %v; want %q", tc.arg, err, tc.want)
		}
	}
}

// TestLoadNetworkHelpFlag: --help and -h in the network slot are the help
// flag, not a network (DM #1182: `bssh show --help` said only "no network
// --help", which the owner typed twice): the line points at the command that
// prints help.
func TestLoadNetworkHelpFlag(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("BSSH_CONFIG_DIR", dir)
	if err := os.WriteFile(filepath.Join(dir, "home.net"), []byte("alpha local\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, arg := range []string{"--help", "-h"} {
		_, err := loadNetwork(arg, nil)
		want := "no network " + arg + " (" + arg + " is the help flag, not a network: bssh help prints every command, and bssh COMMAND --help its flags); known networks: home"
		if err == nil || err.Error() != want {
			t.Errorf("help flag in the network slot = %v; want %q", err, want)
		}
	}
}

// TestHelpFlagAfterEveryCommand: --help and -h after a command word are its
// help, for every command (DM #1182): `bssh show --help` said "no network
// --help", `bssh add --help` "want NETWORK MEMBER SSH-DESTINATION, got 1
// arguments", and `bssh new --help` created a network named --help. They
// print the usage text and exit 0. A session is not a command: `bssh home -h`
// runs -h on home, and `--` ends the flags, so `bssh remove home -- --help`
// still removes a member named --help.
func TestHelpFlagAfterEveryCommand(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("BSSH_CONFIG_DIR", dir)
	t.Setenv("BSSH_STATE_DIR", t.TempDir())
	if err := os.WriteFile(filepath.Join(dir, "home.net"), []byte("alpha local\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, cmd := range []string{"show", "add", "remove", "new", "networks", "join"} {
		for _, flag := range []string{"--help", "-h"} {
			var err error
			out := captureStdout(t, func() {
				err = dispatch(context.Background(), &run{}, cmd, []string{flag})
			})
			if err != nil || out != usageText {
				t.Errorf("bssh %s %s = %q, %v; want the usage text, no error", cmd, flag, out, err)
			}
		}
	}
	// Nothing was created or changed on the way.
	paths, listErr := netfile.List(dir)
	if listErr != nil || len(paths) != 1 {
		t.Errorf("networks after help = %v, %v; want only home", paths, listErr)
	}
	// usage keeps its own flag set: it prints its flags on stderr and is not
	// an error (runUsage's flag.ErrHelp branch).
	err := dispatch(context.Background(), &run{}, "usage", []string{"--help"})
	if err != nil {
		t.Errorf("bssh usage --help = %v; want no error", err)
	}
	// -- ends the flags: after it, --help is an argument the command sees, not
	// help (usage takes none, so it says so).
	out := captureStdout(t, func() {
		err = dispatch(context.Background(), &run{}, "usage", []string{"--", "--help"})
	})
	if err == nil || !strings.Contains(err.Error(), "usage takes no arguments") {
		t.Errorf("bssh usage -- --help = %q, %v; want the arguments error", out, err)
	}
}

// TestLoadNetworkSaysWhichConfigDirHidTheNetwork (DM #1175): with
// BSSH_CONFIG_DIR pointing at a scratch dir holding only demo, `bssh home ...`
// said "no machine home in demo" and never named the directory that made home
// vanish. When the name is in the default config dir instead, the error says so
// and how to get it back.
func TestLoadNetworkSaysWhichConfigDirHidTheNetwork(t *testing.T) {
	def := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", def)
	t.Setenv("BSSH_CONFIG_DIR", "")
	if err := os.MkdirAll(filepath.Join(def, "bssh"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(def, "bssh", "home.net"), []byte("alpha local\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	scratch := t.TempDir()
	t.Setenv("BSSH_CONFIG_DIR", scratch)
	if err := os.WriteFile(filepath.Join(scratch, "demo.net"), []byte("beta local\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := loadNetwork("home", nil)
	want := "no network home (home is not in " + scratch + ", where BSSH_CONFIG_DIR=" + scratch +
		" sends the lookup, but it is " + filepath.Join(def, "bssh", "home.net") + ": unset BSSH_CONFIG_DIR to use it); known networks: demo"
	if err == nil || err.Error() != want {
		t.Errorf("hidden network = %v; want %q", err, want)
	}
	// A name in neither directory is unchanged: no claim about the default.
	_, err = loadNetwork("nosuchmachine", nil)
	if err == nil || strings.Contains(err.Error(), "BSSH_CONFIG_DIR") {
		t.Errorf("unknown name = %v; want no BSSH_CONFIG_DIR hint", err)
	}
}

// TestMachineHintNamesAMistypedCommand (#1139): `bssh shwo home` said only
// "no machine shwo in home", blaming the machine when the command was the
// typo. A word one typo from a command now leads with the command to type.
func TestMachineHintNamesAMistypedCommand(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("BSSH_CONFIG_DIR", dir)
	if err := os.WriteFile(filepath.Join(dir, "home.net"), []byte("alpha local\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ arg, want string }{
		{"shwo", "did you mean 'bssh show'? no machine shwo in home"},
		{"netwroks", "did you mean 'bssh networks'? no machine netwroks in home"},
		// A name that is no command typo keeps the plain line.
		{"nosuchmachine", "no machine nosuchmachine in home"},
	} {
		_, err := loadNetwork(tc.arg, nil)
		if err == nil || !strings.HasPrefix(err.Error(), tc.want) {
			t.Errorf("loadNetwork(%q) = %v; want it to start %q", tc.arg, err, tc.want)
		}
	}
}

// TestMemberHintAddsTheMembersState (#1130): a session run that gets a member's
// name where a network goes also says what show says about that member, so an
// offline machine is not only "not a network" -- the DM's one machine, two
// errors. join passes no probe: it must not dial. A member that answers adds
// nothing for a local machine, which is this one.
func TestMemberHintAddsTheMembersState(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("BSSH_CONFIG_DIR", dir)
	if err := os.WriteFile(filepath.Join(dir, "home.net"), []byte("alpha local\nbeta me@192.0.2.1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	asked := map[string]bool{}
	now := func(m netfile.Machine) string {
		asked[m.Name] = true
		return "unreachable (refused)"
	}
	_, err := loadNetwork("beta", now)
	want := `beta is a member of home, not a network: unreachable (refused); once it answers, run on it with 'bssh home "cd /beta && CMD"' (/beta is its whole filesystem)`
	if err == nil || err.Error() != want {
		t.Errorf("member name with a probe = %v; want %q", err, want)
	}
	if !asked["beta"] {
		t.Errorf("the probe was not asked about beta: %v", asked)
	}
	_, err = loadNetwork("/beta/etc/hostname", now)
	want = "beta is a member of home, not a network: unreachable (refused); once it answers, run 'bssh home /beta/etc/hostname'"
	if err == nil || err.Error() != want {
		t.Errorf("member path with a probe = %v; want %q", err, want)
	}
	// A member that answers keeps the suggestion as the thing to type: no
	// state word, since "reachable" is not news.
	reachable := func(netfile.Machine) string { return "reachable" }
	_, err = loadNetwork("beta", reachable)
	want = `beta is a member of home, not a network: run on it with 'bssh home "cd /beta && CMD"' (/beta is its whole filesystem)`
	if err == nil || err.Error() != want {
		t.Errorf("member name with an answering probe = %v; want %q", err, want)
	}
	// No probe (join): the hint is as before.
	if _, err := loadNetwork("beta", nil); err == nil || strings.Contains(err.Error(), "unreachable") {
		t.Errorf("member name without a probe = %v; want the plain hint", err)
	}
}

// TestOtherNetworksSkipsAMemberNetwork: the owner's router is a machine of
// home and also has a router.net, so `bssh nosuchmachine uptime` read
// "other networks: router" as "maybe the machine is in the router network".
// A network named after a member of the first one is not listed.
func TestOtherNetworksSkipsAMemberNetwork(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("BSSH_CONFIG_DIR", dir)
	if err := os.WriteFile(filepath.Join(dir, "home.net"), []byte("alpha local\nrouter 192.0.2.1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "router.net"), []byte("router 192.0.2.1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := loadNetwork("nosuchmachine", nil)
	want := "no machine nosuchmachine in home (home has alpha, router; bssh show home lists them)"
	if err == nil || err.Error() != want {
		t.Errorf("unknown machine with a member-named network = %v; want %q", err, want)
	}
	// A network that shares no name with a member is still offered.
	if err := os.WriteFile(filepath.Join(dir, "lab.net"), []byte("box local\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err = loadNetwork("nosuchmachine", nil)
	want += "; other networks: lab"
	if err == nil || err.Error() != want {
		t.Errorf("unknown machine with an unrelated network = %v; want %q", err, want)
	}
}

// TestNewExistsNamesTheNetwork: `bssh new demo` when demo exists says which
// name is taken. The path is not in the message: netfile.New returns none on
// an existing file, so formatting it left "" and the line read "new:  already
// exists".
func TestNewExistsNamesTheNetwork(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("BSSH_CONFIG_DIR", dir)
	if err := os.WriteFile(filepath.Join(dir, "demo.net"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	err := runNew([]string{"demo"})
	want := fmt.Sprintf("new: demo already exists (%s); pick another name, or edit it with bssh add demo MEMBER SSH-DESTINATION / bssh remove demo MEMBER, or delete the file",
		filepath.Join(dir, "demo.net"))
	if err == nil || err.Error() != want {
		t.Errorf("runNew(demo) = %v; want %q", err, want)
	}
}

// TestNewExtraArgumentShowsTheTwoCommands: `bssh new alpha beta.example`
// (the owner's run, 12-19 20:21Z) said only "want exactly one network name,
// got 2 arguments", which does not show that the second word is a member
// destination `add` takes. The line names both commands that do the job, and
// an argument count that is no swap pair keeps the plain count.
func TestNewExtraArgumentShowsTheTwoCommands(t *testing.T) {
	t.Setenv("BSSH_CONFIG_DIR", t.TempDir())
	err := runNew([]string{"alpha", "beta.example"})
	want := "new: want exactly one network name, got 2 arguments (new takes only NAME: did you mean 'bssh new alpha' then 'bssh add alpha beta.example SSH-DESTINATION'?)"
	if err == nil || err.Error() != want {
		t.Errorf("runNew(alpha beta.example) = %v; want %q", err, want)
	}
	err = runNew([]string{"a", "b", "c"})
	want = "new: want exactly one network name, got 3 arguments"
	if err == nil || err.Error() != want {
		t.Errorf("runNew(a b c) = %v; want %q", err, want)
	}
}

// TestShowFlagIsNamed: `bssh show -c foo` (the owner's 7 runs) said only
// "want at most one network, got 2 arguments", which reads as if -c were a
// network. A dash-leading word is named as the flag it is, with where the
// flags are listed; two plain networks keep the count line.
func TestShowFlagIsNamed(t *testing.T) {
	t.Setenv("BSSH_CONFIG_DIR", t.TempDir())
	r := &run{}
	err := runShow(r, []string{"-c", "foo"})
	want := "show: no flag -c (show takes only an optional NETWORK; bssh help lists the commands, and bssh usage --help its flags)"
	if err == nil || err.Error() != want {
		t.Errorf("runShow(-c foo) = %v; want %q", err, want)
	}
	err = runShow(r, []string{"home", "router"})
	want = "show: want at most one network, got 2 arguments"
	if err == nil || err.Error() != want {
		t.Errorf("runShow(home router) = %v; want %q", err, want)
	}
}

// TestHintWithAnEmptyNetworkName: a file named ".net" is a network whose name
// is the empty string, and netfile.List sorts it first, so the machine hint
// read "no machine is named x:  has alpha; bssh show  lists them". The empty
// name is still accepted elsewhere (`bssh show` prints the path for it), so
// this pins exactly what the line says instead of pretending the file cannot
// exist.
func TestHintWithAnEmptyNetworkName(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("BSSH_CONFIG_DIR", dir)
	if err := os.WriteFile(filepath.Join(dir, ".net"), []byte("zulu local\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "home.net"), []byte("alpha local\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := loadNetwork("nosuchmachine", nil)
	want := "no machine nosuchmachine in  ( has zulu; bssh show  lists them); other networks: home"
	if err == nil || err.Error() != want {
		t.Errorf("unknown machine with an empty network name = %v; want %q", err, want)
	}
}

// TestShowLightMembers: `bssh show` marks a light member as light, says it is
// never joined, and says whether it answers (row 10.1). The adb stand-in on
// PATH answers for one serial and refuses another; the ssh light member is
// unreachable in bounded time (192.0.2.1 is TEST-NET, never routed), but
// whether ssh is refused at once or waits out the 2s bound depends on the
// runner's routing, so only the part both give is pinned here (the reasons
// themselves are TestShowSaysWhyALightMemberDidNotAnswer). CI's runner hung
// on a SYN to TEST-NET and got "no answer within 2s" where this host is
// refused, so a pinned "(refused)" was a false failure.
func TestShowLightMembers(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("BSSH_CONFIG_DIR", dir)
	// "gateway", not "router": the driver may have a real /router mount, and
	// show now names a dead one (#1177), which would replace the dial's line.
	net := "alpha local\ngateway 192.0.2.1 light\nphone adb:good\nother adb:bad\n"
	if err := os.WriteFile(filepath.Join(dir, "home.net"), []byte(net), 0o600); err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	adb := "#!/bin/sh\n[ \"$2\" = good ] || { echo 'error: device not found' >&2; exit 1; }\necho device\n"
	if err := os.WriteFile(filepath.Join(bin, "adb"), []byte(adb), 0o755); err != nil { //nolint:gosec // a test stub
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	out := captureStdout(t, func() {
		if err := runShow(&run{}, []string{"home"}); err != nil {
			t.Fatal(err)
		}
	})
	for _, want := range []string{
		"1. alpha (local",
		"2. gateway (light, ssh 192.0.2.1, read-only; unreachable (",
		"3. phone (light, adb good, read-only; answers (device), never joined)",
		"4. other (light, adb bad, read-only; does not answer: adb bad: error: device not found, never joined)",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("show output does not contain %q:\n%s", want, out)
		}
	}
}

// captureStdout runs f with stdout redirected to a pipe and returns what it
// printed.
func captureStdout(t *testing.T, f func()) string {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	old := os.Stdout
	os.Stdout = w
	defer func() { os.Stdout = old }()
	f()
	_ = w.Close()
	var b strings.Builder
	if _, err := io.Copy(&b, r); err != nil {
		t.Fatal(err)
	}
	_ = r.Close()
	return b.String()
}

// TestShowMemberLine (#1048): a member whose check got no answer is
// `unreachable (<ssh's reason>)` and its joined question is `joined not
// checked` -- never "not joined", which claims an answer nobody got -- and no
// raw exit status is printed. A failure that is not the connection (a dead
// mount, a refused join script) keeps the check's own line, since it says
// what to do and the member did answer. The reason is ssh's, so the test uses
// constructed errors instead of a real connection: a network's ssh may be
// unavailable here (a wake refuses it), and the wording is what is pinned.
// The two words for one state are the point: show's `unreachable` is what a
// command reports as `<name> is offline`.
func TestShowMemberLine(t *testing.T) {
	beta := netfile.Machine{Name: "beta", Host: "192.0.2.1", Kind: netfile.SSH}
	deadMount := "/beta is mounted but not answering (a dead mount); unmount it: fusermount3 -uz /beta, or restart beta"
	for _, tc := range []struct {
		name      string
		m         netfile.Machine
		joinedErr error
		probeErr  error
		want      string
	}{
		{
			"no answer",
			beta,
			errors.New("beta: ssh: connect to host 192.0.2.1 port 22: Connection refused: exit status 255"),
			errors.New("beta: ssh: connect to host 192.0.2.1 port 22: Connection refused: exit status 255"),
			"ssh 192.0.2.1; unreachable (refused), joined not checked",
		},
		{
			"key refused",
			beta,
			errors.New("beta: beta@192.0.2.1: Permission denied (publickey).: exit status 255"),
			errors.New("beta: beta@192.0.2.1: Permission denied (publickey).: exit status 255"),
			// The refused key says what to run, as a command's reason does.
			"ssh 192.0.2.1; unreachable (permission denied, the key was refused; run bssh join beta), joined not checked",
		},
		{
			// #1061: ssh's phrase comes after its own ": ", so the
			// reason must be matched on the whole message.
			"network unreachable",
			beta,
			errors.New("beta: ssh: connect to host 192.0.2.1 port 22: Network is unreachable: exit status 255"),
			errors.New("beta: ssh: connect to host 192.0.2.1 port 22: Network is unreachable: exit status 255"),
			"ssh 192.0.2.1; unreachable (no route to host), joined not checked",
		},
		{
			// #1203: the network-wide check is shared, so its words are
			// not this member's. Here the check was refused at once while
			// the member's own probe was cut by show's bound: the reason
			// is the probe's, in words, not the check's "refused".
			"check's reason is not the member's",
			beta,
			errors.New("checking gamma: gamma: refused: ssh is allowed only in test containers"),
			fmt.Errorf("beta: %w: signal: killed", context.DeadlineExceeded),
			"ssh 192.0.2.1; unreachable (no answer within 2s), joined not checked",
		},
		{
			// #1061: show's own bound returned before ssh's
			// ConnectTimeout: nobody answered.
			"show bound",
			beta,
			fmt.Errorf("beta: %w", context.DeadlineExceeded),
			fmt.Errorf("beta: %w", context.DeadlineExceeded),
			"ssh 192.0.2.1; unreachable (no answer within 2s), joined not checked",
		},
		{
			"member answered, check failed",
			beta,
			errors.New(deadMount),
			nil,
			"ssh 192.0.2.1; reachable, joined not checked: " + deadMount,
		},
		{
			// #1067: ssh was refused before it ran (a policy shim),
			// and a plain command to the member fails too: nothing
			// connected, so the member is unreachable, with the probe's
			// own words -- not `reachable` with the check's text.
			"probe refused too",
			beta,
			errors.New("checking me: beta: refused: ssh is allowed only in test containers"),
			errors.New("beta: refused: ssh is allowed only in test containers: exit status 2"),
			"ssh 192.0.2.1; unreachable (refused), joined not checked",
		},
		{
			// #1186: the joined check is network-wide and its first
			// failure may be another member's. This member answered
			// its probe, so it is reachable and the other member's
			// timeout is said on the line, not as this member's state.
			"another member failed the check",
			beta,
			errors.New("checking gamma: gamma: ssh: connect to host gamma port 22: Connection timed out: exit status 255"),
			nil,
			"ssh 192.0.2.1; reachable, joined not checked: checking gamma: gamma: ssh: connect to host gamma port 22: Connection timed out",
		},
		{
			// #1186: the check was cut by show's bound (the gamma
			// timed out): one line naming the member, not Go's error
			// chain ("gamma: : context deadline exceeded: signal: killed").
			"another member's check was cut",
			beta,
			fmt.Errorf("checking gamma: gamma: : %w: signal: killed", context.DeadlineExceeded),
			nil,
			"ssh 192.0.2.1; reachable, joined not checked: checking gamma: no answer within 2s",
		},
		{
			// #1206: a policy shim refused ssh before it ran. The member
			// was never asked, so the line says that and what a person
			// can do, not the shim's words about the environment.
			"another member's ssh was refused before it ran",
			beta,
			errors.New("checking gamma: gamma: refused: ssh is allowed only in test containers"),
			nil,
			"ssh 192.0.2.1; reachable, joined not checked: checking gamma: ssh was refused before it ran; run bssh join gamma there",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := memberLine("home", tc.m, tc.joinedErr, "", tc.probeErr, map[string]bool{"gamma": true})
			// A prefix: the join hint adds where join is the owner's act
			// when a wake sets BSSH_NO_JOIN.
			if !strings.HasPrefix(got, tc.want) {
				t.Errorf("memberLine = %q, want it to start %q", got, tc.want)
			}
			if strings.Contains(got, "exit status") {
				t.Errorf("show repeats a raw error: %q", got)
			}
		})
	}
}

// TestShowMemberLineJoinOnlyWhenReachable: the line names a join only for a
// member a plain command reached (#1288: "run bssh join alpha there" on a
// machine that refuses ssh -- a command the reader would fail at).
func TestShowMemberLineJoinOnlyWhenReachable(t *testing.T) {
	t.Setenv("BSSH_NO_JOIN", "")
	beta := netfile.Machine{Name: "beta", Host: "192.0.2.1", Kind: netfile.SSH}
	shim := errors.New("checking gamma: gamma: refused: ssh is allowed only in test containers")
	got := memberLine("home", beta, shim, "", nil, map[string]bool{"beta": true, "gamma": true})
	if !strings.Contains(got, "checking gamma: ssh was refused before it ran; run bssh join gamma there") {
		t.Errorf("a reachable gamma: memberLine = %q, want the join named", got)
	}
	got = memberLine("home", beta, shim, "", nil, map[string]bool{"beta": true, "gamma": false})
	// gamma's own line says it does not answer, so this line repeats
	// neither its reason nor a join (#1338): nothing but the state is left.
	if want := "ssh 192.0.2.1; reachable, joined not checked"; got != want {
		t.Errorf("an unreachable gamma: memberLine = %q, want %q", got, want)
	}
}

// TestShowNamesADeadMount (#1177): /router was a dead mount while show said
// only "unreachable (refused), never joined", so nothing on the line named the
// mount or the unmount. With the mount dead, the member's state is the
// dead-mount line, whatever ssh would say, for a light member and an ssh one.
func TestShowNamesADeadMount(t *testing.T) {
	line := "/router is mounted but not answering (a dead mount); unmount it: fusermount3 -uz /router, or restart bssh"
	orig := deadMountAt
	deadMountAt = func(p string) string {
		if p == "/router" {
			return line
		}
		return ""
	}
	defer func() { deadMountAt = orig }()
	for _, m := range []netfile.Machine{
		{Name: "router", Host: "router", Kind: netfile.Light},
		{Name: "router", Host: "192.0.2.1", Kind: netfile.SSH},
	} {
		got := answerState(context.Background(), m, showWait)
		if got != line {
			t.Errorf("%s member on a dead mount = %q, want the dead-mount line %q", m.Kind, got, line)
		}
	}
}

// TestShowKeepsAnotherMembersReasonOffTheLine (#1338): the joined check is
// network-wide and returns its first failure, often on a member that does not
// answer. That member's own line already says why, so a member that answered
// keeps the bare `joined not checked` instead of repeating it -- while a
// failure naming a member that answered is kept, since nothing else says it.
func TestShowKeepsAnotherMembersReasonOffTheLine(t *testing.T) {
	beta := netfile.Machine{Name: "beta", Host: "192.0.2.1", Kind: netfile.SSH}
	gammaDown := errors.New("checking gamma: gamma: refused: ssh is allowed only in test containers")
	got := memberLine("home", beta, gammaDown, "", nil, map[string]bool{"beta": true, "gamma": false})
	if want := "ssh 192.0.2.1; reachable, joined not checked"; got != want {
		t.Errorf("gamma did not answer: memberLine = %q, want %q", got, want)
	}
	got = memberLine("home", beta, gammaDown, "", nil, map[string]bool{"beta": true, "gamma": true})
	if !strings.Contains(got, "joined not checked: checking gamma:") {
		t.Errorf("gamma answered: memberLine = %q, want gamma's check text kept", got)
	}
	// A failure that names no member (a dead mount) is not dropped.
	dead := errors.New("/beta is mounted but not answering (a dead mount)")
	got = memberLine("home", beta, dead, "", nil, map[string]bool{"beta": true})
	if !strings.Contains(got, "joined not checked: "+dead.Error()) {
		t.Errorf("dead mount: memberLine = %q, want the line kept", got)
	}
}

// machine, but never joined: show must not claim "joined" (every command
// refused with "demo is not joined yet"). It names the missing entries and
// what to run, and in a wake it says join is the owner's act instead of
// sending the reader to a join bssh refuses there.
func TestShowSaysNotJoined(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("BSSH_CONFIG_DIR", dir)
	t.Setenv("BSSH_SKIP", "")
	net := "me local\nsecond local\n"
	if err := os.WriteFile(filepath.Join(dir, "demo.net"), []byte(net), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ noJoin, want string }{
		{"", "not joined: me:/second, second:/me missing; run bssh join demo)"},
		{"1", "not joined: me:/second, second:/me missing; run bssh join demo (join is the owner's act here, BSSH_NO_JOIN=1: run it from the owner's shell))"},
	} {
		t.Setenv("BSSH_NO_JOIN", tc.noJoin)
		out := captureStdout(t, func() {
			if err := runShow(&run{}, []string{"demo"}); err != nil {
				t.Fatal(err)
			}
		})
		if !strings.Contains(out, tc.want) {
			t.Errorf("BSSH_NO_JOIN=%q: show output does not contain %q:\n%s", tc.noJoin, tc.want, out)
		}
		if strings.Contains(out, "reachable, joined)") {
			t.Errorf("BSSH_NO_JOIN=%q: show claims a member is joined on an unjoined network:\n%s", tc.noJoin, out)
		}
	}
}

// TestShowChecksEachMemberItself (#1144): the joined check asks every member
// for every other member's /<name>, and its runner must be the member being
// asked. It captured the outer loop's member instead, so every member's line
// listed one member's missing entries: with 4 members where only beta lacked
// /gamma, every line said "alpha:/gamma, beta:/gamma, gamma:/gamma missing". A stub
// ssh answers which /<name> entries its member lacks (by the host it was
// given), so the missing list can only be right if each check ran on its own
// member.
func TestShowChecksEachMemberItself(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("BSSH_CONFIG_DIR", dir)
	t.Setenv("BSSH_SKIP", "")
	t.Setenv("BSSH_NO_JOIN", "")
	net := "beta beta.stub\ngamma gamma.stub\ndelta delta.stub\n"
	if err := os.WriteFile(filepath.Join(dir, "home.net"), []byte(net), 0o600); err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	// ssh ... HOST sh, the script on stdin: only beta lacks /gamma; every
	// other entry is there.
	stub := `#!/bin/sh
# ssh -o ConnectTimeout=2 -o BatchMode=yes HOST sh SCRIPT
host=$5
script=$(cat)
case $host in
beta.stub) if printf %s "$script" | grep -q /gamma; then echo gamma; fi ;;
esac
`
	if err := os.WriteFile(filepath.Join(bin, "ssh"), []byte(stub), 0o755); err != nil { //nolint:gosec // a test stub
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	out := captureStdout(t, func() {
		if err := runShow(&run{}, []string{"home"}); err != nil {
			t.Fatal(err)
		}
	})
	if !strings.Contains(out, "beta:/gamma missing") {
		t.Errorf("show does not name beta:/gamma as missing:\n%s", out)
	}
	for _, wrong := range []string{"beta:/beta", "gamma:/gamma", "delta:/gamma"} {
		if strings.Contains(out, wrong) {
			t.Errorf("show names %s, which is there: a check ran on the wrong member:\n%s", wrong, out)
		}
	}
}

// TestShowOneMemberSaysCommandsRun (#1086, #1101): a one-member scratch
// network runs commands as it is, but /<own name> is missing until join, so
// show said "not joined" alone and read as a refusal. It keeps the missing
// entry and the join, and says what runs -- commands that stay off
// /<own name>, not every command: `cat /<own name>/etc/hostname` fails.
func TestShowOneMemberSaysCommandsRun(t *testing.T) {
	if ownNameLinked("", "showonemember") {
		t.Skip("/showonemember is linked on this machine: the missing case cannot be shown")
	}
	got := memberLine("demo", netfile.Machine{Name: "showonemember", Host: "local", Kind: netfile.Local}, nil, "", nil, nil)
	for _, want := range []string{
		"not joined: /showonemember missing, but commands that stay off /showonemember run",
		"run bssh join demo",
		"for `cd /showonemember`",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("memberLine = %q, want it to contain %q", got, want)
		}
	}
}

// TestOwnNameLinked: only join's own-name link to / counts, not a file or
// directory of that name (#862: show said "joined" on a one-member network
// where /me did not exist, so `cd /me` failed).
func TestOwnNameLinked(t *testing.T) {
	root := t.TempDir()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	if ownNameLinked(root, "alpha") {
		t.Error("a name that is not there counts as linked")
	}
	must(os.Mkdir(filepath.Join(root, "alpha"), 0o750))
	if ownNameLinked(root, "alpha") {
		t.Error("an ordinary directory counts as the own-name link")
	}
	must(os.Remove(filepath.Join(root, "alpha")))
	must(os.Symlink("/nowhere", filepath.Join(root, "alpha")))
	if ownNameLinked(root, "alpha") {
		t.Error("a link to somewhere else counts as the own-name link")
	}
	must(os.Remove(filepath.Join(root, "alpha")))
	// A link whose text cleans to / but that does not resolve: `cd` through it
	// fails, so show must not call it joined either (#862).
	must(os.Symlink("/no-such-prefix/..", filepath.Join(root, "alpha")))
	if ownNameLinked(root, "alpha") {
		t.Error("a link that cleans to / but does not resolve counts as the own-name link")
	}
	must(os.Remove(filepath.Join(root, "alpha")))
	must(os.Symlink("/", filepath.Join(root, "alpha")))
	if !ownNameLinked(root, "alpha") {
		t.Error("join's link to / is not recognized")
	}
}

// TestShowSaysWhyALightMemberDidNotAnswer (#799): the owner saw
// `router ...; unreachable` in show while `bssh router ...` worked, with
// nothing to act on. The reason ssh gave is now named: a refusal, a timeout,
// a refused key (with the join command) or the bound being hit. The member's
// name, which bssh puts in front of ssh's error, is not repeated inside the
// parentheses.
func TestShowSaysWhyALightMemberDidNotAnswer(t *testing.T) {
	router := netfile.Machine{Name: "router", Host: "router", Kind: netfile.Light}
	ctx := context.Background()
	for _, tc := range []struct {
		err  error
		want string
	}{
		{
			errors.New("router: ssh: connect to host router port 22: Connection refused: exit status 255"),
			"unreachable (refused)",
		},
		{
			errors.New("router: ssh: connect to host router port 22: Connection timed out: exit status 255"),
			"unreachable (timed out)",
		},
		{
			errors.New("router: router@router: Permission denied (publickey,password).: exit status 255"),
			"unreachable (permission denied, the key was refused; run bssh join router)",
		},
		{
			errors.New("router: ssh: Could not resolve hostname router: Name or service not known: exit status 255"),
			"unreachable (unknown host name)",
		},
		{
			// An old member's sshd offers only what a newer ssh dropped:
			// ssh names no reason of its own, only the failed negotiation.
			// The offer list runs on and is cut by the caller's one line.
			errors.New("router: Unable to negotiate with router port 22: no matching key exchange method found. Their offer: diffie-hellman-group1-sha1,diffie-hellman-group14-sha1: exit status 255"),
			"unreachable (cannot agree on key exchange, host key or cipher)",
		},
		{errors.New("router: something new: exit status 255"), "unreachable (something new)"},
	} {
		if got := "unreachable (" + sshReason(ctx, router, tc.err) + ")"; got != tc.want {
			t.Errorf("sshReason(%q) = %q, want %q", tc.err, got, tc.want)
		}
	}
	// The show bound being hit is named as such, whatever ssh was saying.
	cut, stop := context.WithCancel(ctx)
	stop()
	if got := sshReason(cut, router, errors.New("router: hanging")); got != "no answer within 2s" {
		t.Errorf("sshReason on a cut context = %q, want the bound", got)
	}
}

// TestVersionFlag: `bssh --version` (and -v, version) prints which build is
// running and exits 0, instead of opening a network named "--version". The
// owner typed exactly that and got "no network --version".
// TestDoubleDashBeforeCommand: `bssh home -- sh -c ...` drops the "--", as
// ssh does, instead of failing with `"--": no command`; a lone "--" is a
// bare shell, which with piped stdin reads its (empty) input and exits 0.
func TestDoubleDashBeforeCommand(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("BSSH_SKIP", "")
	t.Setenv("BSSH_CONFIG_DIR", dir)
	t.Setenv("BSSH_STATE_DIR", t.TempDir())
	if err := os.WriteFile(filepath.Join(dir, "home.net"), []byte("alpha local\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if code := runMain([]string{"home", "--", "echo", "hi-after-dashdash"}); code != 0 {
		t.Errorf("bssh home -- echo ... exited %d, want 0", code)
	}
	if code := runMain([]string{"home", "--"}); code != 0 {
		t.Errorf("bssh home -- exited %d, want 0", code)
	}
	// `bssh -- home ...` is `bssh home ...`: the owner typed the leading "--"
	// and it was taken for a network named "--" (no network --; 347 runs).
	if code := runMain([]string{"--", "home", "echo", "hi-after-leading-dashdash"}); code != 0 {
		t.Errorf("bssh -- home echo ... exited %d, want 0", code)
	}
}

// TestNetworkNamedLikeAMemberRunsThere: `bssh router CMD` when router is
// both a network and a member of it runs CMD on router, in its shell, and
// exits with its status -- as `cd /router && CMD` would (#1304: it ran on
// the driver, printed the driver's syslog, and exited 0, so the owner read
// it as router's). A command that already stands on the member (cd /<name>,
// a /<name>/... path) runs as typed.
func TestNetworkNamedLikeAMemberRunsThere(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("BSSH_SKIP", "")
	t.Setenv("BSSH_CONFIG_DIR", dir)
	t.Setenv("BSSH_STATE_DIR", t.TempDir()) // runMain records every run; never the real log
	if err := os.WriteFile(filepath.Join(dir, "router.net"), []byte("alpha local\nrouter 192.0.2.1 light\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		args []string
	}{
		// The command is routed through router, so it does not run here:
		// before the fix `echo hi` printed hi from this shell and exited 0,
		// reading as router's answer (#1304).
		{args: []string{"router", "echo hi"}},
		// A mere mention of the name is not router's tree: the driver ran
		// these and printed its own answer as router's (#1304 again, after
		// the first fix matched any substring "/router").
		{args: []string{"router", "echo hi; echo http://router/"}},
		{args: []string{"router", "echo hi; echo /routerx"}},
		{args: []string{"router", "echo hi; ls /router-old"}},
	} {
		r := &run{start: time.Now(), cmd: tc.args}
		_ = r.do(context.Background())
		if strings.Contains(r.errOut.String(), "is both a network and a member") || strings.Contains(r.errOut.String(), "not from router") {
			t.Errorf("bssh %q stderr = %q; want no driver-shell hint: the command runs on router", tc.args, r.errOut.String())
		}
		if !strings.Contains(r.errOut.String(), "router") {
			t.Errorf("bssh %q stderr = %q; want router's own line: the command did not go there", tc.args, r.errOut.String())
		}
	}
}

// TestStandsOnMember: only a whole path word under the member counts as
// standing on it. A substring match let `http://router/`, `/routerx` and
// `/router-old` skip the routing, so the command ran in the driver's shell
// and its answer read as the member's (#1304).
func TestStandsOnMember(t *testing.T) {
	for _, tc := range []struct {
		line string
		want bool
	}{
		{"cd /router && ls", true},
		{"cat /router/etc/hostname", true},
		{"/router/bin/ls", true},
		{`echo "/router/etc"`, true},
		{"echo /router", true},
		{"echo http://router/status", false},
		{"echo /routerx", false},
		{"ls /router-old", false},
		{"echo router", false},
	} {
		if got := standsOnMember(tc.line, "router"); got != tc.want {
			t.Errorf("standsOnMember(%q) = %v, want %v", tc.line, got, tc.want)
		}
	}
}

// TestNetworkNamedLikeAMemberThatIsThisMachine: `router local` in the file,
// so router's shell is the driver's shell -- /router is /. Saying the command
// does not run on router is false there, and `hostname` is router's own
// answer, so no hint is printed (DM #1265).
func TestNetworkNamedLikeAMemberThatIsThisMachine(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("BSSH_SKIP", "")
	t.Setenv("BSSH_CONFIG_DIR", dir)
	t.Setenv("BSSH_STATE_DIR", t.TempDir())
	if err := os.WriteFile(filepath.Join(dir, "router.net"), []byte("router local\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	r := &run{start: time.Now(), cmd: []string{"router", "hostname"}}
	_ = r.do(context.Background())
	if strings.Contains(r.errOut.String(), "is both a network and a member") || strings.Contains(r.errOut.String(), "not from router") {
		t.Errorf("bssh router hostname with router local stderr = %q; want no hint: the shell is router's own", r.errOut.String())
	}
}

// TestDashCommandSaysQuoteTheLine: `bssh home -c '...'` (ssh's flag copied
// onto bssh) names no command, so the error must say the fix: bssh takes a
// quoted command line after the network, no -c flag. Only -c is a word sh
// takes, so only it names `sh -c "..."`; any other word names a program
// placeholder, since `sh -L` wrote `Illegal option -L` (DM #1344). ssh's port
// forwarding flags (-L, -R, -D) have no shell form at all, so they say bssh
// has none instead of naming a command that would fail (DM #1365).
func TestDashCommandSaysQuoteTheLine(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("BSSH_SKIP", "")
	t.Setenv("BSSH_CONFIG_DIR", dir)
	t.Setenv("BSSH_STATE_DIR", t.TempDir())
	if err := os.WriteFile(filepath.Join(dir, "home.net"), []byte("alpha local\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ flag, form string }{
		{"-c", `quote the command line: bssh home 'sh -c "..."'`},
		{"-h", `quote the command line: bssh home 'PROGRAM -h ...'`},
		{"--version", `quote the command line: bssh home 'PROGRAM --version ...'`},
		{"-v", `quote the command line: bssh home 'PROGRAM -v ...'`},
		{"-x", `quote the command line: bssh home 'PROGRAM -x ...'`},
		{"-L", `bssh has no port forwarding, and -L is ssh's flag`},
		{"-R", `bssh has no port forwarding, and -R is ssh's flag`},
		{"-D", `bssh has no port forwarding, and -D is ssh's flag`},
		// The spec attached (-L8080:host:80) is the same flag; it got the
		// "quote the command line" line, which reads as "then -L works".
		{"-L8080:localhost:80", `bssh has no port forwarding, and -L is ssh's flag`},
		{"-R9000:localhost:22", `bssh has no port forwarding, and -R is ssh's flag`},
		{"-D1080", `bssh has no port forwarding, and -D is ssh's flag`},
	} {
		flag := tc.flag
		t.Run(flag, func(t *testing.T) {
			errOut := captureStderr(t, func() {
				if code := runMain([]string{"home", flag, "echo", "hi"}); code != 127 {
					t.Errorf("bssh home %s ... exited %d, want 127", flag, code)
				}
			})
			if !strings.Contains(errOut, fmt.Sprintf("%q: no command", flag)) || !strings.Contains(errOut, tc.form) {
				t.Errorf("stderr %q; want the no command line naming %q", errOut, tc.form)
			}
			if !strings.Contains(errOut, "bssh --help, bssh --version") {
				t.Errorf("stderr %q; want bssh's own flags named before the network", errOut)
			}
		})
	}
}

// TestBadSubstitutionWordingThroughCLI: the parser tests in internal/session
// call session.shell directly, so they stayed green at 01992ea^ while the
// owner's binary still said `reached } without matching [ with ]` (stumble
// a13d6bd6). This goes the way the owner types it, bssh NETWORK CMD, and wants
// dash's wording and status for a closed expansion that cannot parse.
func TestBadSubstitutionWordingThroughCLI(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("BSSH_SKIP", "")
	t.Setenv("BSSH_CONFIG_DIR", dir)
	t.Setenv("BSSH_STATE_DIR", t.TempDir()) // runMain records every run; never the real log
	if err := os.WriteFile(filepath.Join(dir, "home.net"), []byte("alpha local\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, cmd := range []string{"echo ${a[1}", "echo ${a[}", "echo ${a[1+]}", "echo ${}"} {
		errOut := captureStderr(t, func() {
			if code := runMain([]string{"home", cmd}); code != 2 {
				t.Errorf("bssh home %q exited %d, want 2", cmd, code)
			}
		})
		if want := "1: Bad substitution"; !strings.Contains(errOut, want) {
			t.Errorf("bssh home %q stderr = %q, want %q like dash", cmd, errOut, want)
		}
	}
}

// TestUsageLastAlone: docs/daily-use.md promises `--last` alone shows the
// last 10 runs, but a flag package cannot tell a bare --last from an absent
// one, so it said "flag needs an argument: -last" (owner report #813). The
// docs also promise the one-dash `-last` is the same flag (#1079: it was
// accepted with a count, but a bare `-last` failed while `--last` worked).
func TestUsageLastAlone(t *testing.T) {
	for _, bare := range []string{"--last", "-last"} {
		t.Run(bare, func(t *testing.T) {
			t.Setenv("BSSH_CONFIG_DIR", t.TempDir())
			state := t.TempDir()
			t.Setenv("BSSH_STATE_DIR", state)
			// Two runs in the log, so a bare --last must list them: an
			// empty log would pass even if the flag were dropped.
			for i := 1; i <= 2; i++ {
				usage.Record(state, usage.Entry{
					When: time.Date(2026, 12, 19, 10, i, 0, 0, time.UTC),
					Who:  "tty", Cmd: fmt.Sprintf("ls %d", i),
				})
			}
			var code int
			out := captureStdout(t, func() {
				code = runMain([]string{"usage", bare})
			})
			if code != 0 {
				t.Fatalf("bssh usage %s exited %d, want 0: %s", bare, code, out)
			}
			// The run logs itself too (every bssh run is in the log), so
			// only the shape is pinned: a last: header and rows, no totals
			// line above it (#1368).
			lines := strings.Split(strings.TrimRight(out, "\n"), "\n")
			if len(lines) < 2 || lines[0] != "last:" || strings.Contains(out, "runs, ") {
				t.Errorf("bssh usage %s stdout %q; want just a last: section (#1368)", bare, out)
			}
			for _, line := range lines[1:] {
				if !strings.HasPrefix(line, "  ") {
					t.Errorf("bssh usage %s row %q, want a last row", bare, line)
				}
			}
			if !strings.Contains(out, "ls 2") {
				t.Errorf("bssh usage %s stdout %q; want the newest run listed", bare, out)
			}
			// --summary brings the totals back, and the last list with them.
			out = captureStdout(t, func() {
				code = runMain([]string{"usage", bare, "--summary"})
			})
			if code != 0 {
				t.Fatalf("bssh usage %s --summary exited %d, want 0: %s", bare, code, out)
			}
			if !strings.Contains(out, "runs, ") || !strings.Contains(out, "last:\n") {
				t.Errorf("bssh usage %s --summary stdout %q; want the totals then the last list", bare, out)
			}
		})
	}
}

// TestUsageLastThenSince: `--last --since 24h` is a bare --last followed by
// a --since, not a bad count: both flags apply. The flag package read the
// --since word as --last's value before the check that worded bad counts.
func TestUsageLastThenSince(t *testing.T) {
	t.Setenv("BSSH_CONFIG_DIR", t.TempDir())
	state := t.TempDir()
	t.Setenv("BSSH_STATE_DIR", state)
	// Recent stamps: --since 24h is measured from the wall clock, so a
	// fixed date in the fixture goes stale and the span drops the runs.
	now := time.Now()
	for i := 1; i <= 2; i++ {
		usage.Record(state, usage.Entry{
			When: now.Add(-time.Duration(3-i) * time.Minute),
			Who:  "tty", Cmd: fmt.Sprintf("ls %d", i),
		})
	}
	var code int
	out := captureStdout(t, func() {
		code = runMain([]string{"usage", "--last", "--since", "24h"})
	})
	if code != 0 {
		t.Fatalf("bssh usage --last --since 24h exited %d, want 0: %s", code, out)
	}
	if !strings.Contains(out, "last:\n") || !strings.Contains(out, "ls 2") {
		t.Errorf("stdout %q; want a last: section listing the runs", out)
	}
}

// TestUsageOnly: --only keeps one caller, named as the who line says it (the
// log's own tty/unit/other accepted too), and a word that is no caller is
// refused in one sentence (#1094: a mind could not see only its own runs).
func TestUsageOnly(t *testing.T) {
	t.Setenv("BSSH_CONFIG_DIR", t.TempDir())
	state := t.TempDir()
	t.Setenv("BSSH_STATE_DIR", state)
	usage.Record(state, usage.Entry{When: time.Date(2026, 12, 19, 10, 1, 0, 0, time.UTC), Who: "unit", Cmd: "mine"})
	usage.Record(state, usage.Entry{When: time.Date(2026, 12, 19, 10, 2, 0, 0, time.UTC), Who: "tty", Cmd: "theirs"})
	for _, only := range []string{"service", "unit"} {
		var code int
		out := captureStdout(t, func() { code = runMain([]string{"usage", "--only", only, "--last", "5"}) })
		if code != 0 {
			t.Fatalf("--only %s exited %d: %s", only, code, out)
		}
		if !strings.Contains(out, "mine") || strings.Contains(out, "theirs") {
			t.Errorf("--only %s stdout %q; want only the service run", only, out)
		}
		if !strings.Contains(out, "who: service") || strings.Contains(out, "terminal") {
			t.Errorf("--only %s stdout %q; want only the service caller", only, out)
		}
	}
	errOut := captureStderr(t, func() {
		if code := runMain([]string{"usage", "--only", "nobody"}); code != 1 {
			t.Errorf("--only nobody exited %d, want 1", code)
		}
	})
	if !strings.Contains(errOut, `--only wants terminal, service or program, not "nobody"`) {
		t.Errorf("stderr %q; want one sentence naming the accepted words", errOut)
	}
}

// TestUsageBadLastIsOneSentence: a bad --last value printed the flag
// package's dump ("invalid value ... for flag -last", or for a negative
// count "flag provided but not defined: -1") instead of a sentence, while
// a stray argument already got one (owner report #1081). A dash word after
// --last is the same mistake: the flag package took it as its value and
// said "flag provided but not defined".
func TestUsageBadLastIsOneSentence(t *testing.T) {
	t.Setenv("BSSH_CONFIG_DIR", t.TempDir())
	t.Setenv("BSSH_STATE_DIR", t.TempDir())
	for _, args := range [][]string{
		{"usage", "--last", "abc"},
		{"usage", "--last", "-1"},
		{"usage", "--last", "-x"},
		{"usage", "-last", "-x"},
		{"usage", "--last=abc"},
	} {
		var code int
		errOut := captureStderr(t, func() { code = runMain(args) })
		if code != 1 {
			t.Errorf("bssh %s exited %d, want 1", strings.Join(args, " "), code)
		}
		if strings.Contains(errOut, "Usage of usage") || strings.Contains(errOut, "for flag") {
			t.Errorf("bssh %s said %q; want one sentence, no flag dump", strings.Join(args, " "), errOut)
		}
		if !strings.Contains(errOut, "--last wants a count") {
			t.Errorf("bssh %s said %q; want a sentence naming --last", strings.Join(args, " "), errOut)
		}
	}
}

// TestUsageBadSinceIsOneSentence: a bad --since value printed the flag
// package's dump, as a bad --last did before #1081.
func TestUsageBadSinceIsOneSentence(t *testing.T) {
	t.Setenv("BSSH_CONFIG_DIR", t.TempDir())
	t.Setenv("BSSH_STATE_DIR", t.TempDir())
	for _, args := range [][]string{
		{"usage", "--since"},
		{"usage", "--since", "abc"},
		{"usage", "--since", "-x"},
		{"usage", "--since=abc"},
		{"usage", "--last", "--since"},
	} {
		var code int
		errOut := captureStderr(t, func() { code = runMain(args) })
		if code != 1 {
			t.Errorf("bssh %s exited %d, want 1", strings.Join(args, " "), code)
		}
		if strings.Contains(errOut, "Usage of usage") || strings.Contains(errOut, "for flag") {
			t.Errorf("bssh %s said %q; want one sentence, no flag dump", strings.Join(args, " "), errOut)
		}
		if !strings.Contains(errOut, "--since wants a duration") {
			t.Errorf("bssh %s said %q; want a sentence naming --since", strings.Join(args, " "), errOut)
		}
	}
}

// TestFlagHelpExitsZero: `bssh usage --help` printed the flags and then
// "bssh: flag: help requested" with exit 1 (#865): asking for help is not a
// failure, as `bssh help` already exits 0.
func TestFlagHelpExitsZero(t *testing.T) {
	t.Setenv("BSSH_CONFIG_DIR", t.TempDir())
	t.Setenv("BSSH_STATE_DIR", t.TempDir())
	t.Setenv("BSSH_NO_JOIN", "") // a wake's join guard; --help touches no machine
	for _, args := range [][]string{{"usage", "--help"}, {"usage", "-h"}, {"join", "--help"}} {
		var code int
		errOut := captureStderr(t, func() { code = runMain(args) })
		if code != 0 {
			t.Errorf("bssh %s exited %d, want 0", strings.Join(args, " "), code)
		}
		if strings.Contains(errOut, "help requested") {
			t.Errorf("bssh %s said %q; want no error line", strings.Join(args, " "), errOut)
		}
	}
}

// TestUsageHelpIsBsshStyle: `bssh usage --help` printed the flag package's
// dump ("Usage of usage:", "-last int") while every other command prints
// bssh's own usage text (the owner ran it twice). It is one line per flag,
// on stdout, with no dump and no error line.
func TestUsageHelpIsBsshStyle(t *testing.T) {
	t.Setenv("BSSH_CONFIG_DIR", t.TempDir())
	t.Setenv("BSSH_STATE_DIR", t.TempDir())
	for _, args := range [][]string{{"usage", "--help"}, {"usage", "-h"}} {
		var code int
		var errOut string
		out := captureStdout(t, func() {
			errOut = captureStderr(t, func() { code = runMain(args) })
		})
		if code != 0 {
			t.Errorf("bssh %s exited %d, want 0", strings.Join(args, " "), code)
		}
		const want = `bssh usage [--since DURATION] [--last COUNT] [--only WHO] [--summary]
  --since DURATION  only runs started within this duration, e.g. 24h
  --last COUNT      list just the COUNT most recent runs with their exit codes (0: the last few);
                    --summary adds the totals, days, errors, slowest and who lines
  --summary         the whole summary, even with --last
  --only WHO        keep only runs by this caller: terminal, service or program
`
		if out != want {
			t.Errorf("bssh %s printed %q; want %q", strings.Join(args, " "), out, want)
		}
		if errOut != "" {
			t.Errorf("bssh %s said %q on stderr; want nothing", strings.Join(args, " "), errOut)
		}
	}
}

// TestUsageUnknownFlagIsOneSentence: `bssh usage --last 3 --fail` printed the
// flag package's dump and "flag provided but not defined: -fail" (the owner's
// run). A flag usage does not have is one mistake: name it and the four it
// takes, with no dump. A known flag is untouched, and a word after -- is an
// operand, not a flag.
func TestUsageUnknownFlagIsOneSentence(t *testing.T) {
	t.Setenv("BSSH_CONFIG_DIR", t.TempDir())
	t.Setenv("BSSH_STATE_DIR", t.TempDir())
	for _, args := range [][]string{
		{"usage", "--fail"},
		{"usage", "--last", "3", "--fail"},
		{"usage", "-x"},
	} {
		var code int
		errOut := captureStderr(t, func() { code = runMain(args) })
		if code != 1 {
			t.Errorf("bssh %s exited %d, want 1", strings.Join(args, " "), code)
		}
		bad := args[len(args)-1]
		if !strings.Contains(errOut, "no flag "+bad) || !strings.Contains(errOut, "--since DURATION, --last COUNT, --only WHO and --summary") {
			t.Errorf("bssh %s said %q; want one sentence naming %s and the flags it takes", strings.Join(args, " "), errOut, bad)
		}
		if strings.Contains(errOut, "Usage of usage") {
			t.Errorf("bssh %s printed the flag dump: %q", strings.Join(args, " "), errOut)
		}
	}
}

func TestVersionFlag(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("BSSH_CONFIG_DIR", dir)
	t.Setenv("BSSH_STATE_DIR", t.TempDir()) // runMain records every run; never the real log
	if err := os.WriteFile(filepath.Join(dir, "home.net"), []byte("alpha local\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, arg := range []string{"--version", "-v", "version"} {
		out := captureStdout(t, func() {
			if code := runMain([]string{arg}); code != 0 {
				t.Errorf("bssh %s exited %d, want 0", arg, code)
			}
		})
		if !strings.HasPrefix(out, "bssh ") || strings.Contains(out, "no network") {
			t.Errorf("bssh %s printed %q; want a version line", arg, out)
		}
	}
}

// TestExitStatusRecorded: a command that exits non-zero by its own choice is
// recorded with its exit code and no error line (the plant keys those as
// "exit status N, no error line"). bssh must not print an error for it, since
// the command's status is not a bssh failure.
func TestExitStatusRecorded(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("BSSH_SKIP", "") // the machine running the tests may set one
	t.Setenv("BSSH_CONFIG_DIR", dir)
	state := t.TempDir()
	t.Setenv("BSSH_STATE_DIR", state) // runMain records every run; never the real log
	if err := os.WriteFile(filepath.Join(dir, "home.net"), []byte("alpha local\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if code := runMain([]string{"home", "exit 4"}); code != 4 {
		t.Fatalf("bssh home 'exit 4' exited %d, want 4", code)
	}
	entries, _, err := usage.ReadLog(usage.Path(state))
	if err != nil || len(entries) != 1 {
		t.Fatalf("log: %d entries, err %v; want one", len(entries), err)
	}
	if e := entries[0]; e.RC != 4 || e.Err != "" {
		t.Errorf("recorded rc %d, err %q; want 4 and no error line", e.RC, e.Err)
	}
}

// TestNoCommandIsLogged: a bare name that is nowhere fails in the shell, which
// prints `bssh: "NAME": no command` and exits 127 (row 3.3). That line starts
// with "bssh:", so the usage log keeps it as the run's error instead of a blank
// "exit status 127, no error line".
func TestNoCommandIsLogged(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("BSSH_SKIP", "") // the machine running the tests may set one
	t.Setenv("BSSH_CONFIG_DIR", dir)
	state := t.TempDir()
	t.Setenv("BSSH_STATE_DIR", state) // runMain records every run; never the real log
	if err := os.WriteFile(filepath.Join(dir, "home.net"), []byte("alpha local\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	captureStderr(t, func() {
		if code := runMain([]string{"home", "nosuchcmd"}); code != 127 {
			t.Errorf("bssh home nosuchcmd exited %d, want 127", code)
		}
	})
	entries, _, err := usage.ReadLog(usage.Path(state))
	if err != nil || len(entries) != 1 {
		t.Fatalf("log: %d entries, err %v; want one", len(entries), err)
	}
	if e := entries[0]; e.RC != 127 || !strings.Contains(e.Err, `"nosuchcmd"`) || !strings.Contains(e.Err, "no command") {
		t.Errorf("recorded rc %d, err %q; want 127 and the no command line", e.RC, e.Err)
	}
}

// TestMissingFileIsLogged: a program run with a path under a member that
// does not exist prints the shell's own line (there is nothing bssh can add:
// neither a machine nor a program is missing) and it is the run's error in
// the usage log, not a blank "exit status 1, no error line".
func TestMissingFileIsLogged(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("BSSH_SKIP", "") // the machine running the tests may set one
	t.Setenv("BSSH_CONFIG_DIR", dir)
	state := t.TempDir()
	t.Setenv("BSSH_STATE_DIR", state) // runMain records every run; never the real log
	if err := os.WriteFile(filepath.Join(dir, "home.net"), []byte("alpha local\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	errOut := captureStderr(t, func() {
		if code := runMain([]string{"home", "cat /alpha/no/such/file"}); code != 1 {
			t.Errorf("bssh home 'cat /alpha/no/such/file' exited %d, want 1", code)
		}
	})
	if !strings.Contains(errOut, "No such file or directory") {
		t.Errorf("stderr %q does not say the file is missing", errOut)
	}
	entries, _, err := usage.ReadLog(usage.Path(state))
	if err != nil || len(entries) != 1 {
		t.Fatalf("log: %d entries, err %v; want one", len(entries), err)
	}
	if e := entries[0]; e.RC != 1 || !strings.Contains(e.Err, "No such file or directory") {
		t.Errorf("recorded rc %d, err %q; want 1 and the missing-file line", e.RC, e.Err)
	}
}

// TestNoJoinFromWake: when BSSH_NO_JOIN=1 is set (the bssh-wake@ units set
// it), join always refuses, and new/add refuse for anything outside the scratch
// config directory (BSSH_CONFIG_DIR) the wake gives bssh: one plain line, exit
// 2, and nothing is created or joined. Inside that scratch directory a test
// network can be built, so a mind can exercise bssh without touching the
// owner's real network. Without the variable everything works as usual, so the
// check is the variable, not a broken command.
func TestNoJoinFromWake(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("BSSH_CONFIG_DIR", dir)
	t.Setenv("BSSH_STATE_DIR", t.TempDir()) // runMain records every run; never the real log
	t.Setenv("BSSH_NO_JOIN", "1")
	outside := filepath.Join(t.TempDir(), "real.net")
	if err := os.WriteFile(outside, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"join", "home"},
		{"add", outside, "beta", "user@192.0.2.1"},
		{"add", outside + ":x", "beta", "user@192.0.2.1"},
	} {
		errOut := captureStderr(t, func() {
			if code := runMain(args); code != 2 {
				t.Errorf("bssh %v exited %d, want 2", args, code)
			}
		})
		if !strings.Contains(errOut, "BSSH_NO_JOIN=1") || !strings.Contains(errOut, "ask the owner") {
			t.Errorf("bssh %v said %q; want one line naming BSSH_NO_JOIN and the owner", args, errOut)
		}
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Errorf("refused commands left %v in the config dir (err %v); want nothing", entries, err)
	}
	if info, err := os.Stat(outside); err != nil || info.Size() != 0 {
		t.Errorf("refused add changed %s (err %v); want it untouched", outside, err)
	}

	// Inside the scratch directory the wake may build a test network.
	if code := runMain([]string{"new", "scratch"}); code != 0 {
		t.Fatalf("bssh new scratch inside BSSH_CONFIG_DIR exited %d, want 0", code)
	}
	if code := runMain([]string{"add", "scratch", "beta", "user@192.0.2.1"}); code != 0 {
		t.Fatalf("bssh add scratch inside BSSH_CONFIG_DIR exited %d, want 0", code)
	}
	if _, err := os.Stat(filepath.Join(dir, "scratch.net")); err != nil {
		t.Errorf("scratch network not built: %v", err)
	}

	// Pointing BSSH_CONFIG_DIR at the owner's default config dir is not a
	// scratch dir: the guard still refuses, and unset is the default too.
	// XDG_CONFIG_HOME keeps the default inside a temp dir, so a bug here
	// cannot write to the real one.
	xdg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", xdg)
	def := filepath.Join(xdg, "bssh")
	for _, cfg := range []string{def, ""} {
		t.Setenv("BSSH_CONFIG_DIR", cfg)
		errOut := captureStderr(t, func() {
			if code := runMain([]string{"new", "real"}); code != 2 {
				t.Errorf("BSSH_CONFIG_DIR=%q: bssh new exited %d, want 2", cfg, code)
			}
		})
		if !strings.Contains(errOut, "BSSH_NO_JOIN=1") {
			t.Errorf("BSSH_CONFIG_DIR=%q: bssh new said %q; want the wake refusal", cfg, errOut)
		}
		if _, err := os.Stat(filepath.Join(def, "real.net")); err == nil {
			t.Errorf("BSSH_CONFIG_DIR=%q: bssh new wrote into the default config dir", cfg)
		}
	}
	t.Setenv("BSSH_CONFIG_DIR", dir)

	t.Setenv("BSSH_NO_JOIN", "")
	if code := runMain([]string{"new", "other"}); code != 0 {
		t.Fatalf("without BSSH_NO_JOIN, bssh new exited %d, want 0", code)
	}
}

// TestRemove: `bssh remove NETWORK MEMBER` takes a machine out of a network
// without editing the file by hand: the other machines and the comments stay,
// an unknown network or member is refused with what to check, and a wake
// (BSSH_NO_JOIN=1) may only remove from a scratch network.
func TestRemove(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("BSSH_CONFIG_DIR", dir)
	t.Setenv("BSSH_STATE_DIR", t.TempDir()) // runMain records every run; never the real log
	path := filepath.Join(dir, "demo.net")
	if err := os.WriteFile(path, []byte("# two machines\nalpha local\nbeta nobody@192.0.2.1\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	out := captureStdout(t, func() {
		if code := runMain([]string{"remove", "demo", "beta"}); code != 0 {
			t.Errorf("bssh remove demo beta exited %d, want 0", code)
		}
	})
	if !strings.Contains(out, "removed beta") {
		t.Errorf("stdout %q; want the removed member named", out)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if want := "# two machines\nalpha local\n"; string(data) != want {
		t.Errorf("file = %q, want %q", data, want)
	}

	errOut := captureStderr(t, func() {
		if code := runMain([]string{"remove", "demo", "beta"}); code != 1 {
			t.Errorf("removing beta twice exited %d, want 1", code)
		}
	})
	if !strings.Contains(errOut, "no machine beta") || !strings.Contains(errOut, "alpha") {
		t.Errorf("stderr %q; want the unknown member and the ones demo has", errOut)
	}
	if out := captureStderr(t, func() {
		if code := runMain([]string{"remove", "demo"}); code != 1 {
			t.Errorf("remove with one argument exited %d, want 1", code)
		}
	}); !strings.Contains(out, "want NETWORK MEMBER") {
		t.Errorf("stderr %q; want the use line", out)
	}

	// A wake may remove from a scratch network, and is told no for the owner's.
	t.Setenv("BSSH_NO_JOIN", "1")
	if code := runMain([]string{"remove", "demo", "alpha"}); code != 0 {
		t.Errorf("a wake removing from a scratch network exited %d, want 0", code)
	}
	outside := filepath.Join(t.TempDir(), "real.net")
	if err := os.WriteFile(outside, []byte("alpha local\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	errOut = captureStderr(t, func() {
		if code := runMain([]string{"remove", outside, "alpha"}); code != 2 {
			t.Errorf("a wake removing from the owner's network exited %d, want 2", code)
		}
	})
	if !strings.Contains(errOut, "BSSH_NO_JOIN=1") {
		t.Errorf("stderr %q; want the wake refusal", errOut)
	}
	if data, err := os.ReadFile(outside); err != nil || string(data) != "alpha local\n" {
		t.Errorf("the refused remove changed the owner's file: %q, %v", data, err)
	}
}

// TestWakeGuardFollowsSymlinks: the wake guard compares where paths really
// point, so a scratch dir or a network file that is a symlink cannot smuggle
// an edit to the owner's network out of the wake.
func TestWakeGuardFollowsSymlinks(t *testing.T) {
	t.Setenv("BSSH_STATE_DIR", t.TempDir()) // runMain records every run; never the real log
	t.Setenv("BSSH_NO_JOIN", "1")
	// The owner's config dir, kept inside a temp dir by XDG_CONFIG_HOME.
	xdg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", xdg)
	owner := filepath.Join(xdg, "bssh")
	if err := os.MkdirAll(owner, 0o750); err != nil {
		t.Fatal(err)
	}
	ownerFile := filepath.Join(owner, "real.net")
	if err := os.WriteFile(ownerFile, []byte("alpha local\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	// A network file inside the scratch dir that links out of it.
	scratch := t.TempDir()
	t.Setenv("BSSH_CONFIG_DIR", scratch)
	if err := os.Symlink(ownerFile, filepath.Join(scratch, "demo.net")); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"add", "demo", "beta", "user@192.0.2.1"},
		{"remove", "demo", "alpha"},
	} {
		captureStderr(t, func() {
			if code := runMain(args); code != 2 {
				t.Errorf("bssh %v through a symlink exited %d, want 2", args, code)
			}
		})
	}

	// The scratch dir itself is a symlink to the owner's config dir.
	link := filepath.Join(t.TempDir(), "scratch")
	if err := os.Symlink(owner, link); err != nil {
		t.Fatal(err)
	}
	t.Setenv("BSSH_CONFIG_DIR", link)
	for _, args := range [][]string{
		{"new", "fresh"},
		{"add", "real", "beta", "user@192.0.2.1"},
		{"remove", "real", "alpha"},
	} {
		captureStderr(t, func() {
			if code := runMain(args); code != 2 {
				t.Errorf("bssh %v through a symlinked scratch dir exited %d, want 2", args, code)
			}
		})
	}

	if data, err := os.ReadFile(ownerFile); err != nil || string(data) != "alpha local\n" {
		t.Errorf("the owner's file changed: %q, %v", data, err)
	}
	if _, err := os.Stat(filepath.Join(owner, "fresh.net")); err == nil {
		t.Error("bssh new wrote into the owner's config dir through a symlink")
	}
}

// TestEditErrorHints: `bssh remove` and `bssh add` errors show what to type:
// an unknown network lists the known ones, and the two arguments the wrong way
// round (#1137: `bssh remove me2 demo` said only "no network me2") get the
// command that works with the network's own spelling, plus the use line.
func TestEditErrorHints(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("BSSH_CONFIG_DIR", dir)
	t.Setenv("BSSH_STATE_DIR", t.TempDir()) // runMain records every run; never the real log
	if err := os.WriteFile(filepath.Join(dir, "demo.net"), []byte("alpha local\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	errOut := captureStderr(t, func() {
		if code := runMain([]string{"remove", "nosuch", "beta"}); code != 1 {
			t.Errorf("removing from an unknown network exited %d, want 1", code)
		}
	})
	if !strings.Contains(errOut, "known networks: demo") {
		t.Errorf("stderr %q; want the known networks", errOut)
	}
	if strings.Contains(errOut, "did you mean") {
		t.Errorf("stderr %q; no hint when the second argument is no network either", errOut)
	}
	for _, tc := range []struct {
		args  []string
		wants []string
	}{
		{
			[]string{"remove", "me2", "demo"},
			[]string{"no network me2", "did you mean 'bssh remove demo me2'", "usage: bssh remove NAME MEMBER"},
		},
		{
			[]string{"add", "alpha", "demo", "1.2.3.4"},
			[]string{"no network alpha", "did you mean 'bssh add demo alpha 1.2.3.4'", "usage: bssh add NAME MEMBER SSH-DESTINATION"},
		},
	} {
		errOut = captureStderr(t, func() {
			if code := runMain(tc.args); code != 1 {
				t.Errorf("%v exited %d, want 1", tc.args, code)
			}
		})
		for _, want := range tc.wants {
			if !strings.Contains(errOut, want) {
				t.Errorf("%v: stderr %q; want %q", tc.args, errOut, want)
			}
		}
	}
}

// TestColonFormNamesTheWayIn (#1315): `bssh home:beta uptime` said "no machine
// home:beta in home (home has alpha, beta, ...)", denying a machine it then
// listed, because NETWORK:MACHINE is no bssh syntax. When both halves are real
// the line names the form that runs on the member; a colon that is not that
// keeps the plain machine line.
func TestColonFormNamesTheWayIn(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("BSSH_CONFIG_DIR", dir)
	if err := os.WriteFile(filepath.Join(dir, "home.net"), []byte("alpha local\nbeta me@192.0.2.1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := loadNetwork("home:beta", nil)
	want := `home:beta is not a form bssh takes: run on the member with 'bssh home "cd /beta && CMD"' (/beta is its whole filesystem)`
	if err == nil || err.Error() != want {
		t.Errorf("NETWORK:MACHINE = %v; want %q", err, want)
	}
	// The network's own name in the first half is the network's, whatever it
	// is called: home:alpha reads home.
	_, err = loadNetwork("home:alpha", nil)
	want = `home:alpha is not a form bssh takes: run on the member with 'bssh home "cd /alpha && CMD"' (/alpha is its whole filesystem)`
	if err == nil || err.Error() != want {
		t.Errorf("NETWORK:MACHINE with a local member = %v; want %q", err, want)
	}
	for _, arg := range []string{"home:nosuch", "nosuch:beta", "home:", ":beta"} {
		_, err := loadNetwork(arg, nil)
		if err == nil || strings.Contains(err.Error(), "not a form bssh takes") {
			t.Errorf("%q = %v; want the plain machine line", arg, err)
		}
	}
	// A member's name in the first half is not a network, so the colon line
	// claims nothing: the plain machine line stays.
	_, err = loadNetwork("beta:x", nil)
	if err == nil || strings.Contains(err.Error(), "not a form bssh takes") {
		t.Errorf("member:x = %v; want the plain machine line", err)
	}
}
