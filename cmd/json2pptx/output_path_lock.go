package main

import (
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
// shared file would hold only one render while both report success with their
// own content_hash, and submit_visual_review (pptx_revision must equal the
// artifact's sha256) and render_deck_thumbnails (cache keyed on file content)
// could never complete for the render that lost.
//
// Two defences. Distinct default names, so independent renders do not aim at
// the same path in the first place; and a lock per target path, so when two
// renders DO aim at the same file (the caller asked for it) the write and the
// hash-read that follows cannot interleave with another render's write.

// outputPathLocks holds one reference-counted mutex per absolute output path
// that some goroutine currently holds or waits for. An entry is removed when
// its last holder unlocks, so the map is bounded by the number of in-flight
// renders rather than growing with every distinct output path a long-lived
// MCP server ever wrote (go-slide-creator-tcxsq). Removing only at refcount
// zero is what keeps a waiter from being handed a different mutex than the
// holder's.
var outputPathLocks = struct {
	mu    sync.Mutex
	locks map[string]*outputPathLock
}{locks: make(map[string]*outputPathLock)}

type outputPathLock struct {
	mu   sync.Mutex
	refs int // holders plus waiters; guarded by outputPathLocks.mu
}

// lockOutputPath serializes writes to one output path, returning the unlock
// function. Paths are compared after cleaning and resolving to absolute form so
// two spellings of the same file share a lock. The unlock function must be
// called exactly once.
func lockOutputPath(path string) func() {
	key := path
	if abs, err := filepath.Abs(path); err == nil {
		key = filepath.Clean(abs)
	}
	outputPathLocks.mu.Lock()
	l := outputPathLocks.locks[key]
	if l == nil {
		l = &outputPathLock{}
		outputPathLocks.locks[key] = l
	}
	l.refs++
	outputPathLocks.mu.Unlock()

	l.mu.Lock()
	return func() {
		l.mu.Unlock()
		outputPathLocks.mu.Lock()
		l.refs--
		if l.refs == 0 {
			delete(outputPathLocks.locks, key)
		}
		outputPathLocks.mu.Unlock()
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
