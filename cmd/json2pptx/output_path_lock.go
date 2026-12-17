package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"path/filepath"
	"strings"
	"sync"
	"unicode"
)

// Output-path serialization and naming (go-slide-creator-tngh).
//
// Two renders must not share an output path unless the caller asked for it: a
// later render replaces the earlier artifact, invalidating its content hash
// for submit_visual_review and render_deck_thumbnails.
//
// Distinct default names separate independent renders. Writers to an explicit
// shared target lock publication so the overwrite check describes the file
// that writer replaced. They compute their hashes from private candidates.

// outputPathLocks holds one reference-counted lock per absolute output path
// that some goroutine currently holds or waits for. An entry is removed when
// its last holder unlocks, so the map is bounded by the number of in-flight
// renders rather than growing with every distinct output path a long-lived
// MCP server ever wrote (go-slide-creator-tcxsq). Removing only at refcount
// zero is what keeps a waiter from being handed a different lock than the
// holder's.
var outputPathLocks = struct {
	mu    sync.Mutex
	locks map[string]*outputPathLock
}{locks: make(map[string]*outputPathLock)}

type outputPathLock struct {
	token chan struct{}
	refs  int // holders plus waiters; guarded by outputPathLocks.mu
}

// lockOutputPath serializes writes to one output path, returning the unlock
// function. Paths are compared after cleaning and resolving to absolute form so
// two spellings of the same file share a lock. The unlock function must be
// called exactly once.
func lockOutputPath(path string) func() {
	unlock, _ := lockOutputPathContext(context.Background(), path)
	return unlock
}

func lockOutputPathContext(ctx context.Context, path string) (func(), error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	key := path
	if abs, err := filepath.Abs(path); err == nil {
		key = filepath.Clean(abs)
	}
	outputPathLocks.mu.Lock()
	l := outputPathLocks.locks[key]
	if l == nil {
		l = &outputPathLock{token: make(chan struct{}, 1)}
		outputPathLocks.locks[key] = l
	}
	l.refs++
	outputPathLocks.mu.Unlock()

	release := func() {
		outputPathLocks.mu.Lock()
		l.refs--
		if l.refs == 0 {
			delete(outputPathLocks.locks, key)
		}
		outputPathLocks.mu.Unlock()
	}
	select {
	case l.token <- struct{}{}:
		return func() {
			<-l.token
			release()
		}, nil
	case <-ctx.Done():
		release()
		return nil, ctx.Err()
	}
}

// deckSpecOutputFilename derives a collision-free default filename for a
// DeckSpec render: a slug of the deck title plus a short digest of the spec and
// effective template. A retry stays idempotent while a second-template review
// preserves the original artifact and its content hash.
func deckSpecOutputFilename(title string, specBytes []byte, templateIdentity string) string {
	slug := slugForFilename(title)
	if slug == "" {
		slug = "deck"
	}
	h := sha256.New()
	_, _ = h.Write([]byte(templateIdentity))
	_, _ = h.Write([]byte{0})
	_, _ = h.Write(specBytes)
	sum := h.Sum(nil)
	return slug + "-" + hex.EncodeToString(sum[:])[:8] + ".pptx"
}

// slugForFilename reduces a title to lowercase ASCII words joined by hyphens,
// capped at slugMaxLen runes so a long title cannot produce an unwieldy path.
func slugForFilename(title string) string {
	const slugMaxLen = 48
	var b strings.Builder
	lastHyphen := true // suppress a leading hyphen
	for _, r := range strings.ToLower(title) {
		switch {
		case r < unicode.MaxASCII && (unicode.IsLetter(r) || unicode.IsDigit(r)):
			b.WriteRune(r)
			lastHyphen = false
		case !lastHyphen && b.Len() < slugMaxLen:
			b.WriteByte('-')
			lastHyphen = true
		}
		if b.Len() >= slugMaxLen {
			break
		}
	}
	return strings.Trim(b.String(), "-")
}
