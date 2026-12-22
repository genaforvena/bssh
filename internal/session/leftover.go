package session

import (
	"fmt"
	"os"
	"strings"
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
func leftoverPoint(root, name string, unreachable bool) string {
	return leftoverAs(root, name, os.Geteuid(), unreachable)
}

// leftoverAs is leftoverPoint for a given user id: a test runs as the owner of
// its temp directory, so only a uid it passes can show the not-yours case.
// unreachable says the member does not answer now: then no session can mount
// over the directory, and the line must not send the reader to one.
func leftoverAs(root, name string, euid int, unreachable bool) string {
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
	// looking, not a command to paste (DM #1252). The safe fix is a session
	// that mounts over it, but only a member that answers can be mounted:
	// with a session already open and the member not answering, "start a
	// session" is advice that cannot work (DM #1257), so that case says
	// why and what is left instead.
	fix := fmt.Sprintf("start a session, which mounts %s over it", name)
	if unreachable {
		// Not "nothing to do": that reads as "do not touch /<name>", while
		// the directory is still served as the member's -- looking at what
		// it holds is exactly what a person should do before deciding
		// anything about it. Only the mount waits for the member.
		//
		// bssh refuses every path under an offline member, so the look
		// must not be one: `bssh home 'ls /<name>'` is answered with this
		// very paragraph, which tells the reader to look and then does not
		// let them (DM #1273). A plain shell on the driver reads the
		// directory; the line says where that shell is, and what the
		// entries are, so the reader does not need one to know what is
		// there (#1276).
		fix = fmt.Sprintf("%s does not answer, so it cannot be mounted over it; until %s is up, look at what it holds from a plain shell on the driver, outside bssh (ls %s: %s), before deciding anything about it",
			name, name, p, entryNames(entries, 4))
	}
	return fmt.Sprintf("/%s is a leftover directory, not %s's mount: a plain shell there reads old files as %s's; %s",
		name, name, name, fix)
}

// entryNames lists what a leftover directory holds, for a reader who cannot
// look through bssh: up to limit names (a directory with a trailing /), then
// how many were left out. os.ReadDir sorts by name, so the line is stable.
func entryNames(entries []os.DirEntry, limit int) string {
	names := make([]string, 0, limit)
	for i, e := range entries {
		if i == limit {
			names = append(names, fmt.Sprintf("and %d more", len(entries)-limit))
			break
		}
		n := e.Name()
		if e.IsDir() {
			n += "/"
		}
		names = append(names, n)
	}
	return strings.Join(names, ", ")
}

// Leftover is leftoverPoint for a caller outside the session, such as
// `bssh show`: the sentence for a leftover at /<name>, else empty.
// unreachable is the member's state now: an answering member gets the
// session fix, one that does not is told why that cannot work.
func Leftover(name string, unreachable bool) string { return leftoverPoint("", name, unreachable) }

// leftoverAt is Leftover as the session's lines use it: a test replaces it to
// put a leftover under a member without writing to /.
var leftoverAt = Leftover

// leftoverSuffix names a leftover after a line about its member, or nothing.
// unreachable is the member's state, as for Leftover.
func leftoverSuffix(name string, unreachable bool) string {
	if l := leftoverAt(name, unreachable); l != "" {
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
