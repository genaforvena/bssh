package session

import (
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestMountRefsCountsUnderFlock(t *testing.T) {
	point := filepath.Join(t.TempDir(), "beta")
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
