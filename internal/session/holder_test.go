package session

import (
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestMountRefsCountsUnderFlock(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TMPDIR", dir) // the lock lives under mountStateDir(), removed with dir
	point := filepath.Join(dir, "beta")
	const n = 20
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			refs, err := openMountRefs(point)
			if err != nil {
				t.Error(err)
				return
			}
			defer refs.close()
			if _, err := refs.add(1, 4242); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	refs, err := openMountRefs(point)
	if err != nil {
		t.Fatal(err)
	}
	defer refs.close()
	if ref, pid := refs.read(); ref != n || pid != 4242 {
		t.Fatalf("after %d adds: ref=%d pid=%d, want %d 4242", n, ref, pid, n)
	}
	for i := 0; i < n; i++ {
		ref, err := refs.add(-1, 0)
		if err != nil {
			t.Fatal(err)
		}
		if want := n - i - 1; ref != want {
			t.Fatalf("drop %d: ref=%d, want %d", i, ref, want)
		}
	}
	// The last drop removes the state file, so a new one starts at zero.
	if _, err := os.Stat(pathsFor(point).state); !os.IsNotExist(err) {
		t.Fatalf("state file after the last drop: %v", err)
	}
	if ref, pid := refs.read(); ref != 0 || pid != 0 {
		t.Fatalf("read after the last drop = %d %d, want 0 0", ref, pid)
	}
}

func TestProcessAlive(t *testing.T) {
	if !processAlive(os.Getpid()) {
		t.Fatal("this process is not alive")
	}
	if processAlive(0) {
		t.Fatal("pid 0 is not a process")
	}
}

// TestSharedMountClose checks the session's half of the holder protocol: a
// "busy" reply keeps the mount, "done" ends it, and a closed connection (a
// killed session) is not an error of the session that is ending.
func TestSharedMountClose(t *testing.T) {
	for _, tc := range []struct {
		reply  string
		hangUp bool
		want   string
	}{
		{reply: "busy\n"},
		{reply: "done\n"},
		{hangUp: true, want: ""},
	} {
		dir := t.TempDir()
		sock := filepath.Join(dir, "s")
		ln, err := net.Listen("unix", sock)
		if err != nil {
			t.Fatal(err)
		}
		got := make(chan string, 1)
		go func() {
			conn, err := ln.Accept()
			if err != nil {
				got <- err.Error()
				return
			}
			defer conn.Close() //nolint:errcheck // test connection
			buf := make([]byte, 16)
			n, _ := conn.Read(buf)
			got <- string(buf[:n])
			if !tc.hangUp {
				_, _ = conn.Write([]byte(tc.reply))
			}
		}()
		conn, err := net.Dial("unix", sock)
		if err != nil {
			t.Fatal(err)
		}
		m := &sharedMount{point: "/beta", conn: conn}
		err = m.close()
		if tc.want == "" && err != nil {
			t.Fatalf("%q: close() = %v", tc.reply, err)
		}
		if tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)) {
			t.Fatalf("%q: close() = %v, want %q", tc.reply, err, tc.want)
		}
		if asked := <-got; asked != "q\n" {
			t.Fatalf("holder was asked %q, want %q", asked, "q\n")
		}
		if m.conn != nil {
			t.Fatal("close kept the connection")
		}
		_ = ln.Close()
	}
}

// TestUnmountLazyWithin: the holder's own unmount is lazy (-z) and bounded.
// A mount whose machine went away keeps a plain fusermount waiting for the
// server forever; the usage log's "bssh show home" hung on exactly that.
func TestUnmountLazyWithin(t *testing.T) {
	dir := t.TempDir()
	log := filepath.Join(dir, "calls")
	stub := "#!/bin/sh\necho \"$@\" >> " + log + "\nexec sleep 30\n"
	if err := os.WriteFile(filepath.Join(dir, "fusermount3"), []byte(stub), 0o755); err != nil { //nolint:gosec // a test stub
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	start := time.Now()
	err := unmountLazyWithin("/beta", 100*time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), "no answer") {
		t.Fatalf("a hung unmount: %v, want it given up on", err)
	}
	if elapsed := time.Since(start); elapsed > 5*time.Second {
		t.Fatalf("unmountLazyWithin took %s, want it bounded", elapsed)
	}
	calls, readErr := os.ReadFile(log)
	if readErr != nil {
		t.Fatal(readErr)
	}
	if got := strings.TrimSpace(string(calls)); got != "-uz /beta" {
		t.Fatalf("fusermount was asked %q, want %q", got, "-uz /beta")
	}
}

// A forward mount is keyed by its machine too: two networks that both have a
// /beta member, on different machines, must not share one holder. Sharing it
// served network two the hostname of network one's beta (found by
// tests/harness/mount-shared-across-networks.sh).
func TestMountKeyNamesTheMachine(t *testing.T) {
	// The shapes acquireMount passes: the kind, then its own arguments.
	sshfs := func(host string) []string {
		return []string{"sshfs", host + ":/", "/beta", "-f", "-o", "reconnect"}
	}
	if a, b := mountKey("/beta", sshfs("one")), mountKey("/beta", sshfs("two")); a == b {
		t.Fatalf("two machines at /beta share the key %q", a)
	}
	if a, b := mountKey("/beta", sshfs("one")), mountKey("/beta", sshfs("one")); a != b {
		t.Fatalf("one machine at /beta has two keys %q and %q", a, b)
	}
	nfs := func(host string) []string { return []string{"nfs", host} }
	if a, b := mountKey("/x", nfs("one")), mountKey("/x", nfs("two")); a == b {
		t.Fatalf("two machines at /x share the NFS key %q", a)
	}
	back := func(host string) []string { return []string{"back", host, "/beta"} }
	if a, b := mountKey("/alpha", back("one")), mountKey("/alpha", back("two")); a == b {
		t.Fatalf("two machines at /alpha share the reverse key %q", a)
	}
}

// The member a holder's reuse check asks is the host the args name, not a
// slice of the key: a back host may itself contain "@" or "/", and the key is
// a file name built from both. Reading it from the key asked "nfs:nfs:beta"
// (a name no member has) for an NFS mount, so the check was false every time
// and each session mounted its own NFS view instead of reusing the holder's
// (row 9.2).
func TestHolderMemberIsTheHostTheArgsName(t *testing.T) {
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"nfs", "beta", "/alpha"}, "beta"},
		{[]string{"back", "me@host", "/alpha"}, "me@host"},
		{[]string{"sshfs", "beta:/", "/alpha", "-f"}, "beta"},
		{[]string{"light", "n2", "SSH", "n2"}, ""},
		{[]string{"nfs"}, ""},
	} {
		if got := holderMember(c.args); got != c.want {
			t.Errorf("holderMember(%q) = %q, want %q", c.args, got, c.want)
		}
	}
	// The NFS reuse check asks the member itself, not a key-derived name.
	dir := t.TempDir()
	log := filepath.Join(dir, "ssh.log")
	stub := filepath.Join(dir, "ssh")
	if err := os.WriteFile(stub, []byte("#!/bin/sh\necho \"$*\" >> "+log+"\nexit 0\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(stub, 0o755); err != nil { //nolint:gosec // a test stub must be executable
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	key := mountKey("/alpha", []string{"nfs", "beta"})
	if !holderReuseServes(key, "/alpha", []string{"nfs", "beta"}) {
		t.Fatal("an NFS holder is not reused while its mount is on the member")
	}
	if !strings.Contains(lines(t, log), "BatchMode=yes beta ") {
		t.Fatalf("the member was not the one the args name:\n%s", lines(t, log))
	}
}

// Two networks with a member of the same name on different machines want one
// point: the second mount must be refused, naming the first network's member,
// not silently serve the first network's tree (tests/harness/row-9.9.sh).
func TestHolderAtNamesTheLiveHolderOfAPoint(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TMPDIR", dir)
	point := "/beta"
	key := mountKey(point, []string{"sshfs", "one:/", point})
	other := mountKey(point, []string{"sshfs", "two:/", point})
	gamma := mountKey("/gamma", []string{"sshfs", "two:/", "/gamma"})
	held := func(k string, pid int) {
		t.Helper()
		refs, err := openMountRefs(k)
		if err != nil {
			t.Fatal(err)
		}
		if err := refs.write(1, pid); err != nil {
			t.Fatal(err)
		}
		refs.close()
	}
	if got, taken := holderAt(point, key, mountStateDir()); taken {
		t.Fatalf("an empty state dir reports %q as taken", got)
	}
	held(other, os.Getpid())
	if got, taken := holderAt(point, key, mountStateDir()); !taken || got != "two" {
		t.Fatalf("holderAt = %q, %v; want %q, true", got, taken, "two")
	}
	if _, taken := holderAt(point, other, dir); taken {
		t.Fatal("a holder conflicts with itself")
	}
	held(gamma, os.Getpid())
	if err := os.Remove(pathsFor(other).state); err != nil {
		t.Fatal(err)
	}
	if got, taken := holderAt(point, key, mountStateDir()); taken {
		t.Fatalf("/gamma's holder (%q) blocks /beta", got)
	}
	// A dead holder's leftover state blocks nothing: the next session
	// starts a fresh holder.
	held(other, 1<<30)
	if got, taken := holderAt(point, key, mountStateDir()); taken {
		t.Fatalf("a dead holder (%q) still blocks the point", got)
	}
}

// A conflict is only one at this machine's own point: the reverse mount puts
// /<driver> on a member, where another network's /<driver> is another machine.
func TestMountedAtReadsTheMountTable(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mounts")
	table := "sshfs:/ /beta fuse.sshfs rw 0 0\n" +
		"tmpfs /tmp/a\\040b tmpfs rw 0 0\n"
	if err := os.WriteFile(path, []byte(table), 0o600); err != nil {
		t.Fatal(err)
	}
	if !mountedAt("/beta", path) {
		t.Fatal("/beta is in the table")
	}
	if !mountedAt("/tmp/a b", path) {
		t.Fatal("a \\040 escape is a space")
	}
	if mountedAt("/alpha", path) {
		t.Fatal("/alpha is not in the table")
	}
	if mountedAt("/beta", filepath.Join(t.TempDir(), "none")) {
		t.Fatal("a missing table mounts nothing")
	}
}

// The mount now at a point decides whether an old holder is reused: a holder
// whose mount went away must not be attached to, or its session's end unmounts
// the mount a later holder made (measured for row 9.9).
func TestMountSourceIsTheTopMount(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mounts")
	table := "sshfs:/ /beta fuse.sshfs rw 0 0\n" +
		"n3:/ /beta fuse.sshfs rw 0 0\n" +
		"tmpfs /tmp/a\\040b tmpfs rw 0 0\n"
	if err := os.WriteFile(path, []byte(table), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := mountSource("/beta", path); got != "n3:/" {
		t.Fatalf("mountSource(/beta) = %q, want the top mount %q", got, "n3:/")
	}
	if got := mountSource("/tmp/a b", path); got != "tmpfs" {
		t.Fatalf("mountSource(/tmp/a b) = %q, want tmpfs", got)
	}
	if got := mountSource("/alpha", path); got != "" {
		t.Fatalf("mountSource(/alpha) = %q, want none", got)
	}
}

func TestHolderServesMountNamesItsMember(t *testing.T) {
	key := mountKey("/beta", []string{"sshfs", "n2:/", "/beta"})
	if !holderServesMount(key, "n2:/") {
		t.Fatal("the holder of n2 does not serve n2's mount")
	}
	if holderServesMount(key, "n3:/") {
		t.Fatal("the holder of n2 serves n3's mount")
	}
	if holderServesMount(key, "") {
		t.Fatal("no mount is served by a holder")
	}
	back := mountKey("/alpha", []string{"back", "n2", "/alpha"})
	if !holderServesMount(back, "n2:/") || holderServesMount(back, "n3:/") {
		t.Fatal("the reverse holder is not matched by its host")
	}
}

// A running holder is reused only while its mount is still there: a light
// mount's source (bssh:NAME) is not in this machine's table at all, so it is
// not checked, but a back or nfs mount is this machine's at the point on the
// member, and the member is asked (over ssh: a stub answers as a member with
// and without the mount).
func TestHolderReuseCheckIsTheLiveMount(t *testing.T) {
	dir := t.TempDir()
	log := filepath.Join(dir, "ssh.log")
	stub := filepath.Join(dir, "ssh")
	if err := os.WriteFile(stub, []byte("#!/bin/sh\necho \"$*\" >> "+log+"\nexit 0\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(stub, 0o755); err != nil { //nolint:gosec // a test stub must be executable
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))

	if !holderReuseServes("", "", []string{"light", "n2", "SSH", "n2"}) {
		t.Fatal("a light holder is refused by a mount source that does not name its member")
	}
	for _, kind := range []string{"back", "nfs"} {
		key := mountKey("/alpha", []string{kind, "n2"})
		if !holderReuseServes(key, "/alpha", []string{kind, "n2"}) {
			t.Fatalf("%s: a holder is refused while its mount is on the member", kind)
		}
		stubExit(t, stub, 1)
		if holderReuseServes(key, "/alpha", []string{kind, "n2"}) {
			t.Fatalf("%s: a holder is reused after its mount went away on the member", kind)
		}
		stubExit(t, stub, 0)
	}
	if !strings.Contains(lines(t, log), "n2 if [ -r /proc/self/mounts ]; then grep -qsF -- ' /alpha ' /proc/self/mounts; else mount | grep -qF -- '/alpha' || { [ -r /etc/mtab ] && grep -qF -- '/alpha' /etc/mtab; }; fi") {
		t.Fatalf("the member was not asked about the point:\n%s", lines(t, log))
	}
	// The forward mount is checked: a holder of n2 is not reused under a
	// mount whose source is another member. (/proc/self/mounts is this
	// machine's, so the table is the real one.)
	if holderReuseServes(mountKey("/beta", []string{"sshfs", "n2:/", "/beta"}), "/", []string{"sshfs", "n2:/", "/beta"}) {
		t.Fatal("a holder is reused under another member's mount at its point")
	}
}

// A holder that is alive but serves nothing keeps its pid in the state: a
// new holder started for the point reads that pid, takes it for a newer
// holder and exits without serving (#1121: two runs at once, one failing on
// a raw dial error). releaseStaleHolder clears it first, so the new holder
// sees its own pid.
func TestReleaseStaleHolder(t *testing.T) {
	point := t.TempDir() + "/beta"
	refs, err := openMountRefs(point)
	if err != nil {
		t.Fatal(err)
	}
	defer refs.close()
	if err := refs.write(1, os.Getpid()); err != nil {
		t.Fatal(err)
	}
	ref, pid, err := releaseStaleHolder(refs, 1, os.Getpid())
	if err != nil || ref != 0 || pid != 0 {
		t.Fatalf("releaseStaleHolder = %d, %d, %v; want 0, 0, nil", ref, pid, err)
	}
	if ref, pid := refs.read(); ref != 0 || pid != 0 {
		t.Fatalf("state = %d %d after releasing a stale holder; want 0 0", ref, pid)
	}
	// A dead holder's state is no blocker: it is overwritten anyway.
	if err := refs.write(1, 1<<30); err != nil {
		t.Fatal(err)
	}
	if ref, pid, err := releaseStaleHolder(refs, 1, 1<<30); err != nil || ref != 1 || pid != 1<<30 {
		t.Fatalf("releaseStaleHolder for a dead pid = %d, %d, %v; want the state untouched", ref, pid, err)
	}
}

// #1124: a stale holder's count is cleared for a newer one, but its attached
// sessions still drop. Such a drop must neither count against the newer
// holder nor end the old one while sessions are attached to it.
func TestReleaseStaleHolderWithOtherRefs(t *testing.T) {
	point := t.TempDir() + "/beta"
	refs, err := openMountRefs(point)
	if err != nil {
		t.Fatal(err)
	}
	defer refs.close()
	if err := refs.write(3, os.Getpid()); err != nil { // the old holder, three sessions
		t.Fatal(err)
	}
	if _, _, err := releaseStaleHolder(refs, 3, os.Getpid()); err != nil {
		t.Fatal(err)
	}
	// The newer holder takes the point with its own session.
	const newer = 1 << 30 // not alive: only the pid matters here
	if err := refs.write(1, newer); err != nil {
		t.Fatal(err)
	}
	// An old session drops: the newer holder's count stays.
	if ref, superseded, err := refs.addOwn(-1, os.Getpid()); err != nil || !superseded || ref != 0 {
		t.Fatalf("old drop = %d, %v, %v; want superseded, untouched", ref, superseded, err)
	}
	if ref, pid := refs.read(); ref != 1 || pid != newer {
		t.Fatalf("state after an old drop = %d %d; want the newer holder's 1 %d", ref, pid, newer)
	}
	// The newer holder's own drop is the last reference.
	if ref, superseded, err := refs.addOwn(-1, newer); err != nil || superseded || ref != 0 {
		t.Fatalf("newer drop = %d, %v, %v; want 0, false, nil", ref, superseded, err)
	}
}

// #1124: the old holder keeps serving its attached sessions; it does not end
// on a drop taken for the last reference, and it leaves the newer holder's
// files alone.
func TestStaleHolderDropKeepsAttachedSessions(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TMPDIR", dir)
	point := filepath.Join(dir, "beta")
	refs, err := openMountRefs(point)
	if err != nil {
		t.Fatal(err)
	}
	defer refs.close()
	p := pathsFor(point)
	if err := os.WriteFile(p.sock, nil, 0o600); err != nil { // the newer holder's socket
		t.Fatal(err)
	}
	conn, peer := net.Pipe()
	defer peer.Close() //nolint:errcheck // the test's end
	h := &holder{point: point, key: point, paths: p, refs: refs, stop: func() {}}
	h.track(conn)
	if err := refs.write(3, os.Getpid()); err != nil {
		t.Fatal(err)
	}
	if _, _, err := releaseStaleHolder(refs, 3, os.Getpid()); err != nil {
		t.Fatal(err)
	}
	const newer = 1 << 30
	if err := refs.write(1, newer); err != nil {
		t.Fatal(err)
	}
	// The session is still attached: the drop is not the holder's end.
	if last, finish := h.drop(); last {
		finish()
		t.Fatal("a drop of the stale holder was taken for the last reference of the newer one")
	}
	if _, err := os.Stat(p.sock); err != nil {
		t.Fatalf("the newer holder's socket was removed by the stale holder: %v", err)
	}
	if ref, pid := refs.read(); ref != 1 || pid != newer {
		t.Fatalf("state = %d %d; want the newer holder's 1 %d", ref, pid, newer)
	}
}

// #1124: a stale holder is not kept forever. Once its state is owned by a newer
// holder and its last session has detached, a drop ends it -- its listener
// closed, its mount waited for -- without touching the newer holder's files.
func TestStaleHolderEndsAfterLastSession(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TMPDIR", dir)
	point := filepath.Join(dir, "beta")
	refs, err := openMountRefs(point)
	if err != nil {
		t.Fatal(err)
	}
	defer refs.close()
	p := pathsFor(point)
	if err := os.WriteFile(p.sock, nil, 0o600); err != nil { // the newer holder's socket
		t.Fatal(err)
	}
	stopped := false
	h := &holder{point: point, key: point, paths: p, refs: refs, stop: func() { stopped = true }}
	ln, err := net.Listen("unix", filepath.Join(dir, "own.sock"))
	if err != nil {
		t.Fatal(err)
	}
	h.ln = ln
	conn, peer := net.Pipe()
	defer peer.Close() //nolint:errcheck // the test's end
	h.track(conn)
	if err := refs.write(1, os.Getpid()); err != nil {
		t.Fatal(err)
	}
	if _, _, err := releaseStaleHolder(refs, 1, os.Getpid()); err != nil {
		t.Fatal(err)
	}
	const newer = 1 << 30
	if err := refs.write(1, newer); err != nil {
		t.Fatal(err)
	}
	if last, finish := h.drop(); last {
		finish()
		t.Fatal("a drop ended the holder while its session was attached")
	}
	h.untrack(conn)
	last, finish := h.drop()
	if !last {
		t.Fatal("a superseded holder with no sessions left never ends")
	}
	finish()
	if !stopped {
		t.Fatal("the superseded holder's mount was not waited for")
	}
	if _, err := ln.Accept(); err == nil {
		t.Fatal("the superseded holder's listener is still open")
	}
	if _, err := os.Stat(p.sock); err != nil {
		t.Fatalf("the newer holder's socket was removed by the stale holder: %v", err)
	}
	if ref, pid := refs.read(); ref != 1 || pid != newer {
		t.Fatalf("state = %d %d; want the newer holder's 1 %d", ref, pid, newer)
	}
}

// #1124: a session that dials in after a superseded holder's last drop must
// not be served by a holder whose mount was already stopped: serve accepts a
// connection and tracks it without the lock the drop held, so the connection
// is refused (closed) once the holder has ended, and never counted as attached.
func TestSupersededHolderRefusesLateSession(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TMPDIR", dir)
	point := filepath.Join(dir, "beta")
	refs, err := openMountRefs(point)
	if err != nil {
		t.Fatal(err)
	}
	defer refs.close()
	h := &holder{point: point, key: point, paths: pathsFor(point), refs: refs, stop: func() {}}
	ln, err := net.Listen("unix", filepath.Join(dir, "own.sock"))
	if err != nil {
		t.Fatal(err)
	}
	h.ln = ln
	if err := refs.write(1, os.Getpid()); err != nil {
		t.Fatal(err)
	}
	if _, _, err := releaseStaleHolder(refs, 1, os.Getpid()); err != nil {
		t.Fatal(err)
	}
	if err := refs.write(1, 1<<30); err != nil {
		t.Fatal(err)
	}
	last, finish := h.drop()
	if !last {
		t.Fatal("a superseded holder with no sessions left never ends")
	}
	finish()
	conn, peer := net.Pipe()
	defer peer.Close() //nolint:errcheck // the test's end
	if h.track(conn) {
		h.untrack(conn)
		t.Fatal("a connection accepted after the holder ended was counted as attached")
	}
	h.mu.Lock()
	n := len(h.conns)
	h.mu.Unlock()
	if n != 0 {
		t.Fatalf("%d connections attached after the holder ended", n)
	}
	_ = peer.SetDeadline(time.Now().Add(time.Second))
	if _, err := peer.Read(make([]byte, 1)); err == nil {
		t.Fatal("the refused connection was left open")
	}
}

// #1124: a drop that finds the count zero (cleared) while other sessions are
// still attached must not report the last reference.
func TestDropWithAttachedSessionsIsNotLast(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TMPDIR", dir)
	point := filepath.Join(dir, "beta")
	refs, err := openMountRefs(point)
	if err != nil {
		t.Fatal(err)
	}
	defer refs.close()
	stopped := false
	h := &holder{
		point: point, key: point, paths: pathsFor(point), refs: refs,
		stop: func() { stopped = true },
	}
	dropping, peer1 := net.Pipe()
	defer peer1.Close() //nolint:errcheck // the test's end
	attached, peer2 := net.Pipe()
	defer peer2.Close() //nolint:errcheck // the test's end
	h.track(dropping)
	h.track(attached)
	if err := refs.write(1, os.Getpid()); err != nil {
		t.Fatal(err)
	}
	h.untrack(dropping)
	if last, finish := h.drop(); last {
		finish()
		t.Fatal("a drop with a session still attached ended the holder")
	}
	if stopped {
		t.Fatal("the holder's mount was stopped while a session was attached")
	}
}

// stubExit rewrites the ssh stub to exit with status.
func stubExit(t *testing.T, stub string, status int) {
	t.Helper()
	script := "#!/bin/sh\nexit " + strconv.Itoa(status) + "\n"
	if err := os.WriteFile(stub, []byte(script), 0o600); err != nil {
		t.Fatal(err)
	}
}
