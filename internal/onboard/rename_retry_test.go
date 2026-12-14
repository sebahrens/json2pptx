package onboard

import (
	"errors"
	"strings"
	"testing"
)

// A Windows rename onto a file PowerPoint has open is retried once, and the
// failure then names the lock (go-slide-creator-v5y2n).
func TestRenameReplaceRetriesOnlyOnWindows(t *testing.T) {
	old := renameRetryDelay
	renameRetryDelay = 0
	t.Cleanup(func() { renameRetryDelay = old })
	locked := errors.New("The process cannot access the file")

	calls := 0
	err := renameReplaceOn("windows", func(_, _ string) error {
		calls++
		if calls == 1 {
			return locked
		}
		return nil
	}, "a", "b")
	if err != nil || calls != 2 {
		t.Errorf("windows transient lock: err=%v calls=%d, want one retry that succeeds", err, calls)
	}

	calls = 0
	err = renameReplaceOn("windows", func(_, _ string) error { calls++; return locked }, "a", "b")
	if err == nil || calls != 2 || !strings.Contains(err.Error(), "has the file open") || !errors.Is(err, locked) {
		t.Errorf("windows persistent lock: err=%v calls=%d, want the lock named after one retry", err, calls)
	}

	calls = 0
	err = renameReplaceOn("linux", func(_, _ string) error { calls++; return locked }, "a", "b")
	if !errors.Is(err, locked) || calls != 1 {
		t.Errorf("linux: err=%v calls=%d, want no retry", err, calls)
	}
}
