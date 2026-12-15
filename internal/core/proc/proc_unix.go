//go:build !windows

package proc

import (
	"context"
	"io"
	"os/exec"
	"strings"
	"syscall"
	"time"
)

// Configure isolates the child into its own process group so cancellation kills the entire tree.
func Configure(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		Setpgid: true,
	}
}

func killTree(cmd *exec.Cmd, done <-chan error) {
	if cmd.Process == nil {
		return
	}
	_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM)
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		<-done
	}
}

// StartAndWait runs cmd and guarantees full process-group cleanup if ctx is cancelled.
func StartAndWait(ctx context.Context, cmd *exec.Cmd) error {
	Configure(cmd)
	if err := cmd.Start(); err != nil {
		return err
	}

	done := make(chan error, 1)
	go func() {
		done <- cmd.Wait()
	}()

	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		killTree(cmd, done)
		return ctx.Err()
	}
}

// RunStreaming starts cmd, streams stdout lines to onLine, and kills the entire process group
// on ctx cancellation without deadlocking on inherited pipes.
func RunStreaming(ctx context.Context, cmd *exec.Cmd, onLine func(string)) error {
	stdoutPipe, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	Configure(cmd)
	if err := cmd.Start(); err != nil {
		return err
	}

	readDone := make(chan struct{})
	go func() {
		defer close(readDone)
		streamLines(stdoutPipe, onLine)
	}()

	waitDone := make(chan error, 1)
	go func() {
		<-readDone
		waitDone <- cmd.Wait()
	}()

	select {
	case err := <-waitDone:
		return err
	case <-ctx.Done():
		_ = stdoutPipe.Close()
		killTree(cmd, waitDone)
		return ctx.Err()
	}
}

func streamLines(r io.Reader, onLine func(string)) {
	buf := make([]byte, 4096)
	var partial string
	for {
		n, err := r.Read(buf)
		if n > 0 {
			partial += string(buf[:n])
			for {
				idx := strings.IndexAny(partial, "\r\n")
				if idx < 0 {
					break
				}
				line := strings.TrimSpace(partial[:idx])
				partial = partial[idx+1:]
				if line != "" && onLine != nil {
					onLine(line)
				}
			}
		}
		if err != nil {
			if rest := strings.TrimSpace(partial); rest != "" && onLine != nil {
				onLine(rest)
			}
			return
		}
	}
}
