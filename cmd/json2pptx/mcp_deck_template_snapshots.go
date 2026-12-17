package main

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"github.com/sebahrens/json2pptx/internal/template"
)

// Template snapshots for deck revisions (go-slide-creator-qhhgv).
//
// A revision records the digest of the template file and its metadata sidecars.
// Both are kept for faithful restores. When a snapshot has been evicted,
// the response says the earlier appearance cannot be reproduced.

const (
	templateSnapshotEntries  = 8
	templateSnapshotMaxBytes = 256 << 20
)

// templateSnapshotStore holds template inputs by effective digest.
type templateSnapshotStore struct {
	mu    sync.Mutex
	data  map[string]*templateSnapshot
	order []string // oldest first
}

type templateSnapshot struct {
	name     string
	pptx     []byte
	sidecars template.MetadataSidecars
}

func (s *templateSnapshot) size() int { return len(s.pptx) + s.sidecars.Size() }

func newTemplateSnapshotStore() *templateSnapshotStore {
	return &templateSnapshotStore{data: map[string]*templateSnapshot{}}
}

// keep remembers the bytes under their digest. Nil-safe.
func (s *templateSnapshotStore) keep(hash string, data *templateSnapshot) {
	if s == nil || hash == "" || len(data.pptx) == 0 || data.size() > templateSnapshotMaxBytes {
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
		n += d.size()
	}
	return n
}

// load keeps a memory reference alive for the caller even if the store evicts
// it while a restore is running.
func (s *templateSnapshotStore) load(hash string) *templateSnapshot {
	if s == nil || hash == "" {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	snapshot := s.data[hash]
	if snapshot != nil {
		s.touch(hash)
	}
	return snapshot
}

// materialize opens a private template just for this render. The caller
// releases the metadata pin and the scratch file after its last use.
func (s *templateSnapshot) materialize() (string, func(), error) {
	dir, err := os.MkdirTemp("", "json2pptx-template-snapshot-*")
	if err != nil {
		return "", nil, err
	}
	path := filepath.Join(dir, s.name)
	if err := os.WriteFile(path, s.pptx, 0o600); err != nil { // #nosec G703 -- private scratch directory and resolved template basename
		_ = os.RemoveAll(dir)
		return "", nil, err
	}
	unpin := s.sidecars.Pin(path)
	return path, func() {
		unpin()
		_ = os.RemoveAll(dir)
	}, nil
}

func readTemplateSnapshot(path string) (string, *templateSnapshot, error) {
	raw, data, err := readTemplateFile(path)
	if err != nil {
		return "", nil, err
	}
	sidecars := template.ReadMetadataSidecars(path)
	return sidecars.TemplateHash(raw), &templateSnapshot{name: filepath.Base(path), pptx: data, sidecars: sidecars}, nil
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

// currentTemplateHash returns the binding’s current effective digest or ""
// when the template cannot be read.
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
	hash, _, err := readTemplateSnapshot(path)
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
			src.TemplateNote = fmt.Sprintf("the template %s has changed since this deck last ran on it (digest %s, now %s), so slides may look different from the last render; restore an earlier revision to get its original template back while the server holds it", name, digestPrefix(bound.Hash), digestPrefix(now))
		}
		return
	}
	if snapshot := mc.templateSnapshots.load(bound.Hash); snapshot != nil {
		src.Snapshot, src.SnapshotFor = snapshot, bound.Template
		src.TemplateNote = fmt.Sprintf("revision %d was made on template %s (digest %s) and the template has changed since (now %s): this restore renders on the kept copy of the original, so it looks as revision %d did; a later call on this deck_id renders on the current file", revision, name, digestPrefix(bound.Hash), cmp.Or(digestPrefix(now), "missing"), revision)
		return
	}
	src.TemplateNote = fmt.Sprintf("revision %d was made on template %s (digest %s), which has changed since (now %s) and the original is no longer held by this server: the restored spec renders on the CURRENT template and will not look as revision %d did; there is no faithful restore, re-supply the original template to get one", revision, name, digestPrefix(bound.Hash), cmp.Or(digestPrefix(now), "missing"), revision)
}

// pinnedSnapshot is the kept template this call renders on instead of the
// current one, or nil when it renders on the current file. A template the call
// names, or one the restored spec pins that is not the snapshot's, wins.
func (src specSource) pinnedSnapshot(metaTemplate, argTemplate, rawTemplatePath string) *templateSnapshot {
	if src.Snapshot == nil || argTemplate != "" || rawTemplatePath != "" {
		return nil
	}
	if metaTemplate != "" && metaTemplate != src.SnapshotFor {
		return nil
	}
	return src.Snapshot
}
