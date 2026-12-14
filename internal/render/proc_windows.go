//go:build windows

package render

import (
	"fmt"
	"os/exec"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// soffice.exe is a launcher: it starts soffice.bin and waits for it, so killing
// only the direct child on a timeout leaves soffice.bin running with the private
// profile directory locked, and every later conversion blocks on it. Windows has
// no process groups to signal; the equivalent is a Job Object. The child is
// assigned to a job configured with JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE, and a
// job's members include the descendants they spawn, so closing the job handle —
// on cancel, on timeout, on normal completion, or because this process died and
// the OS closed its handles — terminates the whole tree.

const windowsCreationFlags = windows.CREATE_NEW_PROCESS_GROUP | windows.CREATE_NO_WINDOW

// newKillOnCloseJob creates a job object whose members are all terminated when
// its last handle closes.
func newKillOnCloseJob() (windows.Handle, error) {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return 0, fmt.Errorf("create job object: %w", err)
	}
	info := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{
		BasicLimitInformation: windows.JOBOBJECT_BASIC_LIMIT_INFORMATION{
			LimitFlags: windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE,
		},
	}
	if _, err := windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info))); err != nil {
		_ = windows.CloseHandle(job)
		return 0, fmt.Errorf("configure job object: %w", err)
	}
	return job, nil
}

// assignToJob puts the started process into job.
func assignToJob(job windows.Handle, pid int) error {
	h, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(pid))
	if err != nil {
		return fmt.Errorf("open process %d: %w", pid, err)
	}
	defer func() { _ = windows.CloseHandle(h) }()
	if err := windows.AssignProcessToJobObject(job, h); err != nil {
		return fmt.Errorf("assign process %d to job: %w", pid, err)
	}
	return nil
}

// RunGuardedProcess runs cmd inside a kill-on-close Job Object so the whole
// process tree dies with the conversion: when ctx is cancelled (cmd.Cancel
// terminates the job), when the call returns, or when the calling process is
// killed.
func RunGuardedProcess(cmd *exec.Cmd) error {
	job, err := newKillOnCloseJob()
	if err != nil {
		return err
	}
	defer func() { _ = windows.CloseHandle(job) }() // KILL_ON_JOB_CLOSE reaps any survivor

	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.CreationFlags |= windowsCreationFlags
	cmd.Cancel = func() error { return windows.TerminateJobObject(job, 1) }

	if err := cmd.Start(); err != nil {
		return err
	}
	if err := assignToJob(job, cmd.Process.Pid); err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return err
	}
	return cmd.Wait()
}

// RunGuardedLibreOffice preserves the converter-specific API for existing callers.
func RunGuardedLibreOffice(cmd *exec.Cmd) error { return RunGuardedProcess(cmd) }

// setProcessGroup gives the other render subprocesses (ImageMagick, pdftoppm)
// their own process group and no console window; the default context-cancel
// kill of the direct child applies.
func setProcessGroup(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.CreationFlags |= windowsCreationFlags
}
