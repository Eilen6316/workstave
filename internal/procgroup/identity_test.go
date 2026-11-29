package procgroup

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"testing"
)

func TestHelperProcessIdentity(t *testing.T) {
	if os.Getenv("WORKSTAVE_PROCESS_IDENTITY_HELPER") != "1" {
		t.Skip("owned child for process identity tests")
	}
	fmt.Println("ready")
	_, _ = bufio.NewReader(os.Stdin).ReadString('\n')
}

func TestProcessIdentityIncludesStartTimeAndLiveness(t *testing.T) {
	cmd := exec.Command(os.Args[0], "-test.run=^TestHelperProcessIdentity$")
	cmd.Env = append(os.Environ(), "WORKSTAVE_PROCESS_IDENTITY_HELPER=1")
	input, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	output, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = input.Close(); _ = cmd.Wait() }()
	if line, err := bufio.NewReader(output).ReadString('\n'); err != nil || line != "ready\n" {
		t.Fatalf("child readiness=%q err=%v", line, err)
	}
	start, err := StartTime(cmd.Process.Pid)
	if err != nil || start == "" {
		t.Fatalf("start time=%q err=%v", start, err)
	}
	if alive, err := Alive(cmd.Process.Pid, start); err != nil || !alive {
		t.Fatalf("matching process alive=%t err=%v", alive, err)
	}
	if alive, err := Alive(cmd.Process.Pid, start+"-different"); err != nil || alive {
		t.Fatalf("reused PID with different start time alive=%t err=%v", alive, err)
	}
	if _, err := input.Write([]byte("stop\n")); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Wait(); err != nil {
		t.Fatal(err)
	}
	if alive, err := Alive(cmd.Process.Pid, start); err != nil || alive {
		t.Fatalf("exited process alive=%t err=%v", alive, err)
	}
}
