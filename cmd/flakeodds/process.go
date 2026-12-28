//go:build linux || darwin || freebsd || netbsd || openbsd || dragonfly || solaris || aix

package main

import (
	"context"
	"os/exec"
	"syscall"
	"time"
)

// Keep go and its descendants together, even when only we receive the signal.
func execute(ctx context.Context, cmd *exec.Cmd, read func() error) error {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		return err
	}
	group := -cmd.Process.Pid
	done := make(chan error, 1)
	go func() {
		err := read()
		if err != nil {
			syscall.Kill(group, syscall.SIGKILL)
		}
		wait := cmd.Wait()
		if err == nil {
			err = wait
		}
		done <- err
	}()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		syscall.Kill(group, syscall.SIGINT)
	}
	select {
	case err := <-done:
		syscall.Kill(group, syscall.SIGKILL)
		return err
	case <-time.After(time.Second):
		syscall.Kill(group, syscall.SIGKILL)
		return <-done
	}
}
