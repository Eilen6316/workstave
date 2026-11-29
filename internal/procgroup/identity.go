package procgroup

import (
	"errors"
	"fmt"
)

var errProcessNotFound = errors.New("procgroup: process is absent or exited")

// Alive checks a PID against the OS start identity captured at launch. A missing or exited
// process and a reused PID return false. Inspection failures remain errors.
func Alive(pid int, startTime string) (bool, error) {
	if pid <= 0 || startTime == "" {
		return false, fmt.Errorf("procgroup: PID and process start time are required")
	}
	current, err := StartTime(pid)
	if errors.Is(err, errProcessNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return current == startTime, nil
}
