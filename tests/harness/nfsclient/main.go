// Command nfsclient is a userspace NFS client used by
// tests/harness/row-6.0a.sh as the stand-in for a macOS mount_nfs: it mounts
// the port bssh forwards to the member, exercises the file service, checks a
// second mount is refused, then holds the mount until it is signalled.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	nfsclient "github.com/willscott/go-nfs-client/nfs"
	"github.com/willscott/go-nfs-client/nfs/rpc"
)

func main() {
	port := flag.Int("port", 0, "forwarded NFS port on loopback")
	point := flag.String("point", "", "mount point (only used in messages)")
	results := flag.String("results", "", "file to report each checked step to")
	flag.Parse()
	out, err := os.Create(*results)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer func() {
		if err := out.Close(); err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
	}()
	report := func(format string, args ...any) {
		fmt.Fprintf(out, format+"\n", args...)
		_ = out.Sync()
	}
	fail := func(format string, args ...any) {
		report(format, args...)
		os.Exit(1)
	}
	addr := fmt.Sprintf("127.0.0.1:%d", *port)
	c, err := rpc.DialTCP("tcp", addr, false)
	if err != nil {
		fail("dial: %v", err)
	}
	target, err := (&nfsclient.Mount{Client: c}).Mount("/", rpc.AuthNull)
	if err != nil {
		fail("mount: %v", err)
	}
	report("mounted")

	// read: the marker the harness wrote on the driver beforehand.
	f, err := target.Open("tmp/row6-marker")
	if err != nil {
		fail("read open: %v", err)
	}
	data, err := io.ReadAll(f)
	_ = f.Close()
	if err != nil || string(data) != "marker" {
		fail("read = %q, %v; want marker", data, err)
	}
	report("read ok")

	// create
	w, err := target.OpenFile("tmp/row6-new", 0o644)
	if err != nil {
		fail("create: %v", err)
	}
	if _, err := w.Write([]byte("through nfs")); err != nil {
		fail("write: %v", err)
	}
	if err := w.Close(); err != nil {
		fail("close: %v", err)
	}
	report("create ok")

	// chmod
	if err := target.Setattr("tmp/row6-new", nfsclient.Sattr3{Mode: nfsclient.SetMode{SetIt: true, Mode: 0o600}}); err != nil {
		fail("chmod: %v", err)
	}
	report("chmod ok")

	// rename, then read the renamed file back.
	if err := target.Rename("tmp/row6-new", "tmp/row6-renamed"); err != nil {
		fail("rename: %v", err)
	}
	rf, err := target.Open("tmp/row6-renamed")
	if err != nil {
		fail("renamed open: %v", err)
	}
	data, err = io.ReadAll(rf)
	_ = rf.Close()
	if err != nil || string(data) != "through nfs" {
		fail("renamed read = %q, %v; want through nfs", data, err)
	}
	report("rename ok")

	// a second mount must be refused while this one holds the service.
	c2, err := rpc.DialTCP("tcp", addr, false)
	if err != nil {
		fail("second dial: %v", err)
	}
	if _, err := (&nfsclient.Mount{Client: c2}).Mount("/", rpc.AuthNull); err == nil {
		fail("second mount was granted")
	}
	c2.Close()
	report("second mount refused")

	// Hold the mount, like a real mounted filesystem, until umount signals
	// it or the session's stdin closes (bssh closing the session).
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGTERM, syscall.SIGINT)
	select {
	case <-sig:
	case <-stdinClosed():
	}
	c.Close()
	report("stopped")
	_ = point
}

// stdinClosed returns a channel closed when stdin reaches EOF.
func stdinClosed() <-chan struct{} {
	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _ = io.Copy(io.Discard, os.Stdin)
	}()
	return done
}
