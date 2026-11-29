package procgroup

import (
	"errors"
	"fmt"
	"strconv"

	"golang.org/x/sys/windows"
)

// StartTime returns the process creation FILETIME as an opaque decimal identity.
func StartTime(pid int) (string, error) {
	process, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.SYNCHRONIZE, false, uint32(pid))
	if errors.Is(err, windows.ERROR_INVALID_PARAMETER) {
		return "", errProcessNotFound
	}
	if err != nil {
		return "", fmt.Errorf("procgroup: open PID %d for identity: %w", pid, err)
	}
	defer func() { _ = windows.CloseHandle(process) }()
	state, err := windows.WaitForSingleObject(process, 0)
	if err != nil {
		return "", fmt.Errorf("procgroup: inspect PID %d liveness: %w", pid, err)
	}
	if state == windows.WAIT_OBJECT_0 {
		return "", errProcessNotFound
	}
	var creation, exit, kernel, user windows.Filetime
	if err := windows.GetProcessTimes(process, &creation, &exit, &kernel, &user); err != nil {
		return "", fmt.Errorf("procgroup: read PID %d creation time: %w", pid, err)
	}
	return strconv.FormatUint(uint64(creation.HighDateTime)<<32|uint64(creation.LowDateTime), 10), nil
}
