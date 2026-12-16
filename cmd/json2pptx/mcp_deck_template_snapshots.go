package main

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// Template snapshots for deck revisions (go-slide-creator-qhhgv).
//
// A revision records the digest of the template file it was rendered on. The
// bytes are kept, content-addressed, for as long as the server holds them, so
// restoring a revision after the template file was replaced in place renders
// on the original bytes. When the original is gone, the response says that the
// restore cannot be faithful rather than restyling the deck without a word.

const (
	templateSnapshotEntries  = 8
	templateSnapshotMaxBytes = 256 << 20
)

// templateSnapshotStore holds template file bytes by digest.
type templateSnapshotStore struct {
	mu    sync.Mutex
	data  map[string][]byte
	order []string // oldest first
	dir   string
}

func newTemplateSnapshotStore() *templateSnapshotStore {
	return &templateSnapshotStore{data: map[string][]byte{}}
}

// keep remembers the bytes under their digest. Nil-safe.
func (s *templateSnapshotStore) keep(hash string, data []byte) {
	if s == nil || hash == "" || len(data) == 0 || len(data) > templateSnapshotMaxBytes {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.data[hash]; ok {
		s.touch(hash)
		return
	}
	s.data[hash] = data
	s.order = append(s.order, hash)
	for len(s.order) > 1 && (len(s.order) > templateSnapshotEntries || s.bytes() > templateSnapshotMaxBytes) {
		delete(s.data, s.order[0])
		s.order = s.order[1:]
	}
}

func (s *templateSnapshotStore) touch(hash string) {
	for i, h := range s.order {
		if h == hash {
			s.order = append(append(s.order[:i:i], s.order[i+1:]...), hash)
			return
		}
	}
}

func (s *templateSnapshotStore) bytes() int {
	n := 0
	for _, d := range s.data {
		n += len(d)
	}
	return n
}

// file returns a path holding the snapshot's bytes, written once under a
// directory of the process's own, or false when the snapshot is not held.
func (s *templateSnapshotStore) file(hash string) (string, bool) {
	if s == nil || hash == "" {
		return "", false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	data, ok := s.data[hash]
	if !ok {
		return "", false
	}
	if s.dir == "" {
		dir, err := os.MkdirTemp("", "json2pptx-template-snapshots-*")
		if err != nil {
			return "", false
		}
		s.dir = dir
	}
	path := filepath.Join(s.dir, hash[:16]+".pptx")
	if info, err := os.Stat(path); err == nil && info.Size() == int64(len(data)) {
		return path, true
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return "", false
	}
	return path, true
}

// readTemplateFile returns a template file's bytes and their digest.
func readTemplateFile(path string) (hash string, data []byte, err error) {
	data, err = os.ReadFile(path) // #nosec G304 -- the template file a call resolved
	if err != nil {
		return "", nil, err
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), data, nil
}

// currentTemplateHash is the digest of the file a binding resolves to now, or
// "" when it cannot be read.
func (mc *mcpConfig) currentTemplateHash(b deckTemplateSource) string {
	var path string
	switch {
	case b.TemplatePath != "":
		p, d := resolveGuardedTemplatePath("template_path", b.TemplatePath, b.BaseDir)
		if d != nil {
			return ""
		}
		path = p
	case b.Template != "":
		p, cleanup, err := resolveTemplatePath(b.Template, mc.templatesDir)
		if err != nil {
			return ""
		}
		defer cleanup()
		path = p
	default:
		return ""
	}
	hash, _, err := readTemplateFile(path)
	if err != nil {
		return ""
	}
	return hash
}

func digestPrefix(h string) string {
	if len(h) > 12 {
		return h[:12]
	}
	return h
}

// noteTemplateChange sets what a call on a stored deck says about its
// template: that the file changed since the deck last ran on it, and, for a
// restore, whether the original bytes were kept and are used.
func (mc *mcpConfig) noteTemplateChange(src *specSource, bound deckTemplateSource, revision int) {
	if bound.Hash == "" {
		return
	}
	now := mc.currentTemplateHash(bound)
	if now == bound.Hash {
		return
	}
	name := cmp.Or(bound.Template, filepath.Base(bound.TemplatePath))
	if src.Restore == 0 {
		if now != "" {
			src.TemplateNote = fmt.Sprintf("the template file %s has changed since this deck last ran on it (digest %s, now %s), so slides may look different from the last render; restore an earlier revision to get its original template back while the server holds it", name, digestPrefix(bound.Hash), digestPrefix(now))
		}
		return
	}
	if path, ok := mc.templateSnapshots.file(bound.Hash); ok {
		src.Snapshot, src.SnapshotFor = path, bound.Template
		src.TemplateNote = fmt.Sprintf("revision %d was made on template %s (digest %s) and the file has changed since (now %s): this restore renders on the kept copy of the original, so it looks as revision %d did; a later call on this deck_id renders on the current file", revision, name, digestPrefix(bound.Hash), cmp.Or(digestPrefix(now), "missing"), revision)
		return
	}
	src.TemplateNote = fmt.Sprintf("revision %d was made on template %s (digest %s), which has changed since (now %s) and the original is no longer held by this server: the restored spec renders on the CURRENT template and will not look as revision %d did; there is no faithful restore, re-supply the original template to get one", revision, name, digestPrefix(bound.Hash), cmp.Or(digestPrefix(now), "missing"), revision)
}

// pinnedSnapshot is the kept template file this call renders on instead of the
// current one, or "" when it renders on the current file. A template the call
// names, or one the restored spec pins that is not the snapshot's, wins.
func (src specSource) pinnedSnapshot(metaTemplate, argTemplate, rawTemplatePath string) string {
	if src.Snapshot == "" || argTemplate != "" || rawTemplatePath != "" {
		return ""
	}
	if metaTemplate != "" && metaTemplate != src.SnapshotFor {
		return ""
	}
	return src.Snapshot
}
