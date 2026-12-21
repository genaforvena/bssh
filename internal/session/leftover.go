package session

import (
	"fmt"
	"os"
	"syscall"
)

// leftoverPoint names a /<name> that is an ordinary directory of this machine
// -- not a mount, not join's own-name link -- so a plain shell under it serves
// whatever an earlier session or a person left there, not the member's tree.
// `mountpoint` says "is not a mountpoint", and `bssh show` said nothing about
// it: the owner's /alpha held an old tmp/ and x for days, and `cd /alpha` in a
// plain shell read them as alpha's files (DM #1226).
//
// Only the user's own directory is named: join makes the mount point as the
// user who ran it, so a leftover of an earlier session is the user's, while
// /home, /tmp or /usr at a member's name are the system's. Naming those would
// be noise at best and an `rm -rf /home` at worst, so they are left alone and
// get no removal to copy. A missing path is not this either (join makes it),
// and a mount, dead or live, has its own line. root is "" in a run, a
// directory in a test.
func leftoverPoint(root, name string) string {
	return leftoverAs(root, name, os.Geteuid())
}

// leftoverAs is leftoverPoint for a given user id: a test runs as the owner of
// its temp directory, so only a uid it passes can show the not-yours case.
func leftoverAs(root, name string, euid int) string {
	p := root + "/" + name
	info, err := os.Lstat(p)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return ""
	}
	if mountedAt(p, "/proc/self/mounts") {
		return ""
	}
	uid, ok := ownerUID(info)
	if !ok || uid != euid {
		return ""
	}
	// An empty directory is join's own mount point, and a session mounts over
	// it: nothing old is served, and every network before its first session
	// has one. Only a directory that holds something is a leftover.
	entries, err := os.ReadDir(p)
	if err != nil || len(entries) == 0 {
		return ""
	}
	// The message never offers `rm -rf /<name>`: a person reading an error
	// line may copy it, and the directory is only the user's when the
	// ownership check passed -- a removal is something to decide after
	// looking, not a command to paste (DM #1252). A session mounts over it,
	// which is the safe fix the line names.
	return fmt.Sprintf("/%s is a leftover directory, not %s's mount: a plain shell there reads old files as %s's; start a session, which mounts %s over it",
		name, name, name, name)
}

// Leftover is leftoverPoint for a caller outside the session, such as
// `bssh show`: the sentence for a leftover at /<name>, else empty.
func Leftover(name string) string { return leftoverPoint("", name) }

// leftoverAt is Leftover as the session's lines use it: a test replaces it to
// put a leftover under a member without writing to /.
var leftoverAt = Leftover

// leftoverSuffix names a leftover after a line about its member, or nothing.
func leftoverSuffix(name string) string {
	if l := leftoverAt(name); l != "" {
		return "; " + l
	}
	return ""
}

// ownerUID is the uid that owns info, on the platform where the file is
// described by syscall.Stat_t.
func ownerUID(info os.FileInfo) (int, bool) {
	if st, ok := info.Sys().(*syscall.Stat_t); ok {
		return int(st.Uid), true
	}
	return 0, false
}
