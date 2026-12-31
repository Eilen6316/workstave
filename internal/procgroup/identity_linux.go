package procgroup

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"syscall"
)

// StartTime returns the boot identity and /proc start tick. Including the boot identity
// prevents a persisted PID and tick from matching a process after a machine restart.
func StartTime(pid int) (string, error) {
	stat, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	// Linux may return ESRCH on read when the process exits after open.
	if os.IsNotExist(err) || errors.Is(err, syscall.ESRCH) {
		return "", errProcessNotFound
	}
	if err != nil {
		return "", fmt.Errorf("procgroup: read PID %d stat: %w", pid, err)
	}
	start, err := linuxStartTick(string(stat))
	if err != nil {
		return "", err
	}
	boot, err := os.ReadFile("/proc/sys/kernel/random/boot_id")
	if err != nil {
		return "", fmt.Errorf("procgroup: read boot identity: %w", err)
	}
	return strings.TrimSpace(string(boot)) + ":" + start, nil
}

func linuxStartTick(stat string) (string, error) {
	// comm is parenthesized and may contain spaces or closing parentheses. Field 3 follows
	// its final closing parenthesis. starttime is field 22, index 19 in the remaining fields.
	end := strings.LastIndexByte(stat, ')')
	if end < 0 {
		return "", fmt.Errorf("procgroup: malformed process stat command")
	}
	fields := strings.Fields(stat[end+1:])
	if len(fields) < 20 {
		return "", fmt.Errorf("procgroup: process stat is missing the start time")
	}
	if fields[0] == "Z" || fields[0] == "X" {
		return "", errProcessNotFound
	}
	if _, err := strconv.ParseUint(fields[19], 10, 64); err != nil {
		return "", fmt.Errorf("procgroup: parse process start tick: %w", err)
	}
	return fields[19], nil
}
