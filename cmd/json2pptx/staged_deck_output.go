package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
)

// stagedDeckOutput holds a private render candidate beside the destination so
// publication can rename it atomically on the same filesystem.
type stagedDeckOutput struct {
	path        string
	destination string
}

func stageDeckOutput(destination string) (stagedDeckOutput, error) {
	dir := filepath.Dir(destination)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return stagedDeckOutput{}, fmt.Errorf("create output directory: %w", err)
	}
	private, err := os.MkdirTemp(dir, ".json2pptx-")
	if err != nil {
		return stagedDeckOutput{}, fmt.Errorf("stage deck: %w", err)
	}
	return stagedDeckOutput{path: filepath.Join(private, filepath.Base(destination)), destination: destination}, nil
}

func (s stagedDeckOutput) discard() {
	if s.path != "" {
		_ = os.RemoveAll(filepath.Dir(s.path))
	}
}

// publish commits the selected candidate and reports the state of the public
// destination at that point. Discarding a candidate never touches that path.
func (s stagedDeckOutput) publish(ctx context.Context) (bool, error) {
	unlock, err := lockOutputPathContext(ctx, s.destination)
	if err != nil {
		return false, err
	}
	defer unlock()
	return s.publishLocked(ctx)
}

// publishLocked is called while the destination is locked. A deck handle
// update calls it after its revision check and before making that update visible.
func (s stagedDeckOutput) publishLocked(ctx context.Context) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	_, statErr := os.Lstat(s.destination)
	if statErr != nil && !os.IsNotExist(statErr) {
		return false, fmt.Errorf("inspect output: %w", statErr)
	}
	if err := os.Rename(s.path, s.destination); err != nil {
		return false, fmt.Errorf("publish deck: %w", err)
	}
	return statErr == nil, nil
}

func (s stagedDeckOutput) publishResult(ctx context.Context, result *RenderResult) error {
	unlock, err := lockOutputPathContext(ctx, s.destination)
	if err != nil {
		return err
	}
	defer unlock()
	return s.publishResultLocked(ctx, result)
}

func (s stagedDeckOutput) publishResultLocked(ctx context.Context, result *RenderResult) error {
	overwrote, err := s.publishLocked(ctx)
	if err != nil {
		return err
	}
	result.OutputPath = s.destination
	result.Overwrote = overwrote
	result.GenResult.OutputPath = s.destination
	return nil
}
