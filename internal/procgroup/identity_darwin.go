package procgroup

import (
	"errors"
	"fmt"

	"golang.org/x/sys/unix"
)

// StartTime returns the process creation timeval supplied by the Darwin kernel.
func StartTime(pid int) (string, error) {
	process, err := unix.SysctlKinfoProc("kern.proc.pid", pid)
	// The sysctl wrapper reports EIO when the kernel returns an empty process record.
	if errors.Is(err, unix.ESRCH) || errors.Is(err, unix.EIO) {
		return "", errProcessNotFound
	}
	if err != nil {
		return "", fmt.Errorf("procgroup: read PID %d identity: %w", pid, err)
	}
	if process.Proc.P_stat == 5 { // SZOMB
		return "", errProcessNotFound
	}
	return fmt.Sprintf("%d:%d", process.Proc.P_starttime.Sec, process.Proc.P_starttime.Usec), nil
}
