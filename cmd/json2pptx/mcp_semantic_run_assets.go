package main

import (
	"crypto/sha256"
	"fmt"
	"hash"
	"io"
	"os"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
	"github.com/sebahrens/json2pptx/internal/generator"
	"github.com/sebahrens/json2pptx/internal/types"
	"github.com/sebahrens/json2pptx/svggen"
)

// runAssetStamp visits the typed asset fields used by resolveLocalAssetPaths.
// It resolves copies using the same path rules, without changing the compiled
// deck or downloading assets. Unsupported inputs bypass the generation cache.
func runAssetStamp(slides []SlideInput, baseDir string, allowList []string) ([]byte, bool) {
	if hasURLReferences(slides) {
		return nil, false
	}
	s := runAssetHasher{
		baseDir: baseDir, allowList: allowList, h: sha256.New(),
		files: make(map[string][sha256.Size]byte),
	}
	for i := range slides {
		s.slide(&slides[i], i)
		if s.unsupported {
			return nil, false
		}
	}
	return s.h.Sum(nil), true
}

type runAssetHasher struct {
	baseDir     string
	allowList   []string
	h           hash.Hash
	files       map[string][sha256.Size]byte
	unsupported bool
}

func (s *runAssetHasher) slide(slide *SlideInput, i int) {
	if bg := slide.Background; bg != nil && bg.Image != "" {
		path := bg.Image
		findings := applyLocalAssetPath(&path, s.baseDir, diagnostics.CodeBackgroundImagePath, "background", i, "", s.allowList...)
		s.add(bg.Image, path, nil, findings)
	}
	for _, content := range slide.Content {
		s.content(content, i)
	}
	s.grid(slide.ShapeGrid, i)
	walkComposeSegments(slide.Compose, "", func(seg *SegmentInput, _ string) {
		if img := seg.Image; img != nil {
			s.image(img.Path, img.FocalPoint, i)
		}
		s.grid(seg.ShapeGrid, i)
		s.diagram(seg.Diagram, i)
	})
	refs, _ := patternImageRefs(slide, i)
	for _, ref := range refs {
		s.image(ref.img.Path, ref.img.FocalPoint, i)
	}
}

func (s *runAssetHasher) content(content ContentInput, i int) {
	switch content.Type {
	case "image":
		if img := content.ImageValue; img != nil {
			s.image(img.Path, img.FocalPoint, i)
		} else if len(content.Value) > 0 {
			s.unsupported = true // legacy image values are resolved by the converter
		}
	case "diagram":
		if content.DiagramValue == nil && len(content.Value) > 0 {
			s.unsupported = true
		}
		s.diagram(content.DiagramValue, i)
	}
}

func (s *runAssetHasher) grid(grid *ShapeGridInput, i int) {
	if grid == nil {
		return
	}
	for _, row := range grid.Rows {
		for _, cell := range row.Cells {
			if cell == nil {
				continue
			}
			if img := cell.Image; img != nil {
				s.image(img.Path, img.FocalPoint, i)
			}
			for _, ref := range gridCellIcons(cell) {
				s.icon(*ref.Icon, i)
			}
			s.diagram(cell.Diagram, i)
			if cell.Composite != nil {
				s.diagram(cell.Composite.SubDiagram, i)
			}
			s.grid(cell.Grid, i)
		}
	}
}

func (s *runAssetHasher) diagram(diagram *types.DiagramSpec, i int) {
	if diagram == nil {
		return
	}
	if diagram.Type == "timeline" && timelineExternalIcons(diagram.Data) {
		s.unsupported = true
	}
	if !panelFamilyDiagramTypes[diagram.Type] {
		return
	}
	panels, _ := diagram.Data["panels"].([]any)
	for _, panel := range panels {
		if fields, ok := panel.(map[string]any); ok {
			if icon := panelIconToInput(fields["icon"]); icon != nil {
				s.icon(*icon, i)
			}
		}
	}
}

func (s *runAssetHasher) icon(icon IconInput, i int) {
	if icon.URL != "" {
		s.unsupported = true
	}
	if icon.Path == "" || s.unsupported {
		return
	}
	raw := icon.Path
	findings := resolveIconInputPath(&icon, s.baseDir, i, "", s.allowList...)
	s.add(raw, icon.Path, nil, findings)
}

func (s *runAssetHasher) image(raw string, focal *types.ImageFocalPoint, i int) {
	if raw == "" || s.unsupported {
		return
	}
	path := raw
	findings := applyImageAsset(&path, &focal, s.baseDir, i, "", s.allowList...)
	// Placeholder names and geometry are already in the serialized input.
	if generator.IsPlaceholderImage(raw) {
		s.unsupported = anyDiagnosticError(findings)
		return
	}
	s.add(raw, path, focal, findings)
}

func (s *runAssetHasher) add(raw, path string, focal *types.ImageFocalPoint, findings []diagnostics.Diagnostic) {
	if s.unsupported || anyDiagnosticError(findings) {
		s.unsupported = true
		return
	}
	sum, seen := s.files[path]
	if !seen {
		var ok bool
		sum, ok = fingerprintRegularFile(path)
		if !ok {
			s.unsupported = true
			return
		}
		s.files[path] = sum
	}
	// Pack metadata can supply a focal point even when the file and authored
	// path have not changed.
	fmt.Fprintf(s.h, "%q %q %x %+v\n", raw, path, sum, focal)
}

const maxFingerprintAssetBytes = 64 << 20

func fingerprintRegularFile(path string) ([sha256.Size]byte, bool) {
	var digest [sha256.Size]byte
	info, err := os.Stat(path) // #nosec G304 G703 -- the normal asset resolver checked the path
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxFingerprintAssetBytes {
		return digest, false
	}
	f, err := os.Open(path) // #nosec G304 G703 -- the normal asset resolver checked the path
	if err != nil {
		return digest, false
	}
	defer func() { _ = f.Close() }()
	info, err = f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxFingerprintAssetBytes {
		return digest, false
	}
	h := sha256.New()
	n, err := io.Copy(h, io.LimitReader(f, maxFingerprintAssetBytes+1))
	if err != nil || n != info.Size() || n > maxFingerprintAssetBytes {
		return digest, false
	}
	h.Sum(digest[:0])
	return digest, true
}

// Timeline's legacy SVG renderer can load icons itself. It owns their relative
// path and network semantics, so a timeline with external icons skips reuse.
func timelineExternalIcons(data map[string]any) bool {
	for _, key := range []string{"activities", "events", "items", "phases", "milestones"} {
		switch entries := data[key].(type) {
		case []any:
			for _, entry := range entries {
				if fields, ok := entry.(map[string]any); ok && timelineExternalIcon(fields) {
					return true
				}
			}
		case []map[string]any:
			for _, fields := range entries {
				if timelineExternalIcon(fields) {
					return true
				}
			}
		}
	}
	return false
}

func timelineExternalIcon(fields map[string]any) bool {
	icon, _ := fields["icon"].(string)
	kind := svggen.ClassifyIcon(icon)
	return kind == svggen.IconKindFilePath || kind == svggen.IconKindURL
}
