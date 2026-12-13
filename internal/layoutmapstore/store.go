// Package layoutmapstore reads and writes the layout-map sidecar stored next
// to a template (go-slide-creator-bmuwc): <template>.layoutmap.json holds the
// kind-to-layout mapping an agent confirmed for that template, so a later
// session or a smaller model reuses it without restating meta.layout_map.
//
// The package knows the file format only. It imports nothing of the engine so
// internal/template can read the never-list while it analyses a template.
package layoutmapstore

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"
)

const (
	// Suffix is appended to the template's path without its .pptx extension.
	Suffix = ".layoutmap.json"
	// Version is the schema version of the sidecar.
	Version = 1
)

// Entry is one stored kind-to-layout binding, the shape of a meta.layout_map
// entry.
type Entry struct {
	Kind   string            `json:"kind"`
	Layout string            `json:"layout"`
	Slots  map[string]string `json:"slots,omitempty"`
}

// File is the sidecar.
type File struct {
	Version int `json:"version"`
	// TemplateSHA256 is the hash of the template file the mapping was
	// verified against; a template that changed since is not described by it.
	TemplateSHA256 string  `json:"template_sha256"`
	LayoutMap      []Entry `json:"layout_map"`
	// Never lists layout ids or names never to select automatically.
	Never []string `json:"never,omitempty"`
}

// PathFor is where the sidecar of the template at templatePath lives.
func PathFor(templatePath string) string {
	return strings.TrimSuffix(templatePath, ".pptx") + Suffix
}

// HashOf is the SHA-256 of the template file.
func HashOf(templatePath string) (string, error) {
	data, err := os.ReadFile(templatePath) // #nosec G304 -- the template path the caller resolved
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}

// Status says what Load found.
type Status int

const (
	// Missing: no sidecar beside the template.
	Missing Status = iota
	// Current: the sidecar describes the template file as it is.
	Current
	// Stale: the template changed since the sidecar was written.
	Stale
)

// Load reads the sidecar of the template at templatePath. A missing sidecar is
// (nil, Missing, nil); one whose hash no longer matches the template is
// returned with Stale and must be ignored by the caller. An unreadable or
// malformed sidecar is an error the caller reports as information, never as a
// failure of the render.
func Load(templatePath string) (*File, Status, error) {
	data, err := os.ReadFile(PathFor(templatePath)) // #nosec G304 G703 -- derived from the resolved template path
	if errors.Is(err, fs.ErrNotExist) {
		return nil, Missing, nil
	}
	if err != nil {
		return nil, Missing, err
	}
	var f File
	if err := json.Unmarshal(data, &f); err != nil {
		return nil, Missing, fmt.Errorf("parse %s: %w", PathFor(templatePath), err)
	}
	hash, err := HashOf(templatePath)
	if err != nil {
		return nil, Missing, err
	}
	if f.TemplateSHA256 != hash {
		return &f, Stale, nil
	}
	return &f, Current, nil
}

// Write stores f as the sidecar of the template at templatePath, stamping the
// template's current hash and the schema version.
func Write(templatePath string, f *File) error {
	hash, err := HashOf(templatePath)
	if err != nil {
		return err
	}
	f.Version = Version
	f.TemplateSHA256 = hash
	if f.LayoutMap == nil {
		f.LayoutMap = []Entry{}
	}
	data, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(PathFor(templatePath), append(data, '\n'), 0o644) // #nosec G306 G703 -- a reviewable sidecar beside the template
}

// CurrentNever is the never-list of the sidecar when it describes the template
// file as it is, else nil. A template without a sidecar costs one failed open.
func CurrentNever(templatePath string) []string {
	f, st, err := Load(templatePath)
	if err != nil || st != Current {
		return nil
	}
	return f.Never
}
