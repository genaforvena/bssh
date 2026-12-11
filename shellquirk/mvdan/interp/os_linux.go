//go:build unix && linux

package interp

import "golang.org/x/sys/unix"

// resourceLimitsExtra adds the resources only Linux names: the lock count and
// the realtime priority, which dash's ulimit -x and -r show.
func init() {
	resourceLimits['x'] = struct {
		resource int
		scale    uint64
	}{unix.RLIMIT_LOCKS, 1}
	resourceLimits['r'] = struct {
		resource int
		scale    uint64
	}{unix.RLIMIT_RTPRIO, 1}
}
