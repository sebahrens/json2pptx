//go:build windows

package render

import (
	"context"
	"os/exec"
	"testing"
	"time"
)

// A cancelled context must end the whole tree, not just the launcher: cmd.exe
// starts ping as a grandchild, as soffice.exe starts soffice.bin, and the guard
// has to return promptly rather than wait out the grandchild.
func TestRunGuardedProcessKillsTreeOnCancel(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	cmd := exec.CommandContext(ctx, "cmd.exe", "/c", "ping -n 30 127.0.0.1 >NUL")
	cmd.WaitDelay = 2 * time.Second
	start := time.Now()
	if err := RunGuardedProcess(cmd); err == nil {
		t.Fatal("expected an error from the cancelled run")
	}
	if elapsed := time.Since(start); elapsed > 10*time.Second {
		t.Fatalf("guard waited %s: the process tree was not killed", elapsed)
	}
}

func TestRunGuardedProcessReportsSuccess(t *testing.T) {
	if err := RunGuardedProcess(exec.Command("cmd.exe", "/c", "exit 0")); err != nil {
		t.Fatalf("RunGuardedProcess: %v", err)
	}
}

func TestProcessAliveWindows(t *testing.T) {
	cmd := exec.Command("cmd.exe", "/c", "exit 0")
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	if processAlive(cmd.Process.Pid) {
		t.Errorf("pid %d of an exited process reported alive", cmd.Process.Pid)
	}
}
