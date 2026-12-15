//go:build windows

package proc

import (
	"context"
	"io"
	"os/exec"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

const createNoWindow = 0x08000000

// Configure suppresses console window flashing on Windows.
func Configure(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: createNoWindow,
	}
}

// StartAndWait attaches the spawned process to a Windows Job Object with KillOnJobClose
// so cancelling ctx terminates the entire child process tree cleanly.
func StartAndWait(ctx context.Context, cmd *exec.Cmd) error {
	Configure(cmd)
	if err := cmd.Start(); err != nil {
		return err
	}

	job, jobErr := createKillOnCloseJob(uint32(cmd.Process.Pid))
	if jobErr == nil {
		defer windows.CloseHandle(job)
	}

	done := make(chan error, 1)
	go func() {
		done <- cmd.Wait()
	}()

	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		if jobErr == nil {
			_ = windows.TerminateJobObject(job, 1)
		} else if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		<-done
		return ctx.Err()
	}
}

// RunStreaming attaches the spawned process to a KillOnJobClose Job Object, streams stdout lines,
// and terminates the entire process tree on ctx cancellation.
func RunStreaming(ctx context.Context, cmd *exec.Cmd, onLine func(string)) error {
	stdoutPipe, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	Configure(cmd)
	if err := cmd.Start(); err != nil {
		return err
	}

	job, jobErr := createKillOnCloseJob(uint32(cmd.Process.Pid))
	if jobErr == nil {
		defer windows.CloseHandle(job)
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
		if jobErr == nil {
			_ = windows.TerminateJobObject(job, 1)
		} else if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		<-waitDone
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

func createKillOnCloseJob(pid uint32) (windows.Handle, error) {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return 0, err
	}
	info := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{
		BasicLimitInformation: windows.JOBOBJECT_BASIC_LIMIT_INFORMATION{
			LimitFlags: windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE,
		},
	}
	if _, err := windows.SetInformationJobObject(
		job,
		windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)),
		uint32(unsafe.Sizeof(info)),
	); err != nil {
		_ = windows.CloseHandle(job)
		return 0, err
	}

	procHandle, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, pid)
	if err != nil {
		_ = windows.CloseHandle(job)
		return 0, err
	}
	defer windows.CloseHandle(procHandle)

	if err := windows.AssignProcessToJobObject(job, procHandle); err != nil {
		_ = windows.CloseHandle(job)
		return 0, err
	}
	return job, nil
}
