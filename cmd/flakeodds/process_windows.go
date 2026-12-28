package main

import (
	"context"
	"os/exec"
)

// The standard library can kill go, but cannot signal its whole tree.
func execute(ctx context.Context, cmd *exec.Cmd, read func() error) error {
	if err := cmd.Start(); err != nil {
		return err
	}
	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-ctx.Done():
			cmd.Process.Kill()
		case <-done:
		}
	}()
	err := read()
	if err != nil {
		cmd.Process.Kill()
	}
	wait := cmd.Wait()
	if err != nil {
		return err
	}
	return wait
}
