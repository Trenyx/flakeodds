package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestSignals(t *testing.T) {
	bin := buildTool(t, t.TempDir())
	for _, sig := range []syscall.Signal{syscall.SIGTERM, syscall.SIGINT} {
		t.Run(sig.String(), func(t *testing.T) {
			mark := filepath.Join(t.TempDir(), "pid")
			t.Setenv("SLEEP_PID", mark)
			cmd := exec.Command(bin, "run", "-n", "2", "./slow")
			cmd.Dir = "../../testdata/demo"
			var diag bytes.Buffer
			cmd.Stderr = &diag
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			defer cmd.Process.Kill()
			done := make(chan error, 1)
			go func() { done <- cmd.Wait() }()
			var pid int
			deadline := time.After(45 * time.Second)
			for pid == 0 {
				select {
				case err := <-done:
					t.Fatalf("%v %s", err, diag.String())
				case <-deadline:
					t.Fatal("test binary did not start")
				case <-time.After(20 * time.Millisecond):
					data, _ := os.ReadFile(mark)
					pid, _ = strconv.Atoi(string(data))
				}
			}
			if err := cmd.Process.Signal(sig); err != nil {
				t.Fatal(err)
			}
			select {
			case <-done:
				if cmd.ProcessState.ExitCode() != 2 || !strings.Contains(diag.String(), "0 of 2 runs completed") {
					t.Fatal(cmd.ProcessState, diag.String())
				}
			case <-time.After(5 * time.Second):
				t.Fatal("signal hung")
			}
			if err := syscall.Kill(pid, 0); err != syscall.ESRCH {
				syscall.Kill(pid, syscall.SIGKILL)
				t.Fatalf("test binary %d still present: %v", pid, err)
			}
		})
	}
}
