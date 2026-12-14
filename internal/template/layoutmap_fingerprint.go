package template

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"

	"github.com/sebahrens/json2pptx/internal/layoutmapstore"
	"github.com/sebahrens/json2pptx/internal/types"
)

func init() { layoutmapstore.Fingerprinter = LayoutFingerprint }

// fingerprintQuantumEMU buckets placeholder geometry to a quarter inch, so a
// re-save that jitters a coordinate does not change the fingerprint.
const fingerprintQuantumEMU = int64(228600)

// LayoutFingerprint identifies the layouts of the template at path: their
// names and the type and box of every placeholder. It survives a re-save in
// PowerPoint or an installer rewrite, which change the file hash but not the
// layouts, so a layout-map sidecar keyed by it keeps its never-list
// (go-slide-creator-48mo0).
func LayoutFingerprint(path string) (string, error) {
	reader, err := OpenTemplate(path)
	if err != nil {
		return "", err
	}
	defer func() { _ = reader.Close() }()
	layouts, err := ParseLayouts(reader)
	if err != nil {
		return "", err
	}
	return fingerprintLayouts(layouts), nil
}

func fingerprintLayouts(layouts []types.LayoutMetadata) string {
	lines := make([]string, 0, len(layouts))
	for i := range layouts {
		l := &layouts[i]
		parts := make([]string, 0, len(l.Placeholders))
		for _, ph := range l.Placeholders {
			parts = append(parts, fmt.Sprintf("%s:%d,%d,%d,%d", ph.Type,
				ph.Bounds.X/fingerprintQuantumEMU, ph.Bounds.Y/fingerprintQuantumEMU,
				ph.Bounds.Width/fingerprintQuantumEMU, ph.Bounds.Height/fingerprintQuantumEMU))
		}
		sort.Strings(parts)
		lines = append(lines, strings.Join(strings.Fields(l.Name), " ")+"|"+strings.Join(parts, ";"))
	}
	sort.Strings(lines)
	sum := sha256.Sum256([]byte(strings.Join(lines, "\n")))
	return hex.EncodeToString(sum[:])
}
