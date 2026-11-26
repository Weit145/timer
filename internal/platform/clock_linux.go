//go:build linux

package platform

import (
	"time"

	"golang.org/x/sys/unix"
)

// BootTime includes suspend time and is unaffected by wall clock adjustments.
func BootTime() (time.Duration, error) {
	var ts unix.Timespec
	if err := unix.ClockGettime(unix.CLOCK_BOOTTIME, &ts); err != nil {
		return 0, err
	}
	return time.Duration(ts.Sec)*time.Second + time.Duration(ts.Nsec), nil
}
