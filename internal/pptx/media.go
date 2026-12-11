// Package pptx provides PPTX file manipulation primitives.
package pptx

import (
	"fmt"
	"path"
	"regexp"
	"strconv"
	"strings"
)

// MediaDir is the standard path for media files in a PPTX package.
const MediaDir = "ppt/media/"

// mediaNamePattern matches media filenames like "image1.png", "image2.svg"
var mediaNamePattern = regexp.MustCompile(`^image(\d+)\.(\w+)$`)

// MediaAllocator manages allocation of media file names.
// It tracks existing media files and allocates new names deterministically.
type MediaAllocator struct {
	maxImageNum int               // highest imageN number seen
	allocated   map[string]string // source identifier -> allocated path
	existing    map[string]bool   // set of existing media paths
}

// NewMediaAllocator creates a new media allocator.
// It should be initialized with existing media paths from the package.
func NewMediaAllocator() *MediaAllocator {
	return &MediaAllocator{
		maxImageNum: 0,
		allocated:   make(map[string]string),
		existing:    make(map[string]bool),
	}
}

// ScanPaths scans a list of paths to find existing media files.
// This is useful when working with paths directly without a Package.
func (m *MediaAllocator) ScanPaths(paths []string) {
	for _, p := range paths {
		if strings.HasPrefix(p, MediaDir) {
			m.existing[p] = true
			m.updateMaxFromPath(p)
		}
	}
}

// updateMaxFromPath extracts the image number from a path and updates maxImageNum.
func (m *MediaAllocator) updateMaxFromPath(mediaPath string) {
	// Extract filename
	filename := path.Base(mediaPath)
	matches := mediaNamePattern.FindStringSubmatch(filename)
	if len(matches) < 2 {
		return
	}

	num, err := strconv.Atoi(matches[1])
	if err != nil {
		return
	}

	if num > m.maxImageNum {
		m.maxImageNum = num
	}
}

// Allocate allocates a new media path for the given extension.
// The sourceID is used for deduplication - if the same sourceID is allocated twice,
// the same path is returned.
//
// Extension should be lowercase without a leading dot (e.g., "png", "svg").
func (m *MediaAllocator) Allocate(extension string, sourceID string) string {
	// Check if already allocated
	if existing, ok := m.allocated[sourceID]; ok {
		return existing
	}

	// Normalize extension
	ext := strings.ToLower(strings.TrimPrefix(extension, "."))

	// Allocate next number
	m.maxImageNum++
	filename := fmt.Sprintf("image%d.%s", m.maxImageNum, ext)
	fullPath := MediaDir + filename

	// Track allocation
	m.allocated[sourceID] = fullPath
	m.existing[fullPath] = true

	return fullPath
}

// NextImageNum returns the next image number that would be allocated,
// without allocating it. Generator tests use it to assert allocation order.
func (m *MediaAllocator) NextImageNum() int {
	return m.maxImageNum + 1
}

// AllocatePNG allocates a new PNG media path.
func (m *MediaAllocator) AllocatePNG(sourceID string) string {
	return m.Allocate("png", sourceID)
}

// MediaFilename extracts just the filename from a media path.
func MediaFilename(mediaPath string) string {
	return path.Base(mediaPath)
}
