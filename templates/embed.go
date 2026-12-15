// Package templates embeds the default .pptx template files into the binary.
// This allows md2pptx to work without a separate templates directory on disk.
// The per-layout preview thumbnails under previews/ (make template-previews)
// are embedded too, so recommend_visual can point at them for embedded
// templates.
package templates

import "embed"

// Keep this list explicit: a local, gitignored PPTX in templates/ must not
// silently become part of the shipped binary or change built-in discovery.
// TestBuiltinTemplateCoverage checks it against tracked template files.
//
//go:embed atlas-multimaster.pptx harbor-artwork.pptx midnight-blue.pptx studio-rail.pptx warm-coral.pptx previews/atlas-multimaster previews/harbor-artwork previews/midnight-blue previews/studio-rail previews/warm-coral
var Embedded embed.FS
