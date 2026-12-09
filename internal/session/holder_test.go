package session

import (
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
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
