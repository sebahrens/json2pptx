package template

import (
	"archive/zip"
	"strings"

	"github.com/sebahrens/json2pptx/internal/types"
)

// layoutThemeResolver resolves the theme a layout renders with through the
// OOXML chain layout -> slide master -> theme part (go-slide-creator-m6wue). A
// template with two masters on different themes therefore resolves each layout
// against ITS master's theme, not the primary master's. Results are cached per
// master, so a 66-layout template parses each theme once.
type layoutThemeResolver struct {
	src         partSource
	primaryPath string
	byMaster    map[string]resolvedMasterTheme
}

type resolvedMasterTheme struct {
	themePath string
	theme     types.ThemeInfo
	ok        bool
}

func newLayoutThemeResolver(src partSource) *layoutThemeResolver {
	return &layoutThemeResolver{src: src, primaryPath: primaryThemePath(src), byMaster: map[string]resolvedMasterTheme{}}
}

// forLayout returns the layout's master and theme part and, when that theme is
// not the primary master's theme, the layout's own ThemeInfo (colours, fonts,
// the master's colour map). differs is false when the layout shares the primary
// theme, the relationship chain cannot be resolved, or the theme part is
// unreadable: the caller then keeps using the template-level theme.
func (r *layoutThemeResolver) forLayout(layoutID string) (master, themePath string, theme types.ThemeInfo, differs bool) {
	master, err := MasterPathForLayout(r.src.read, layoutID)
	if err != nil {
		return "", "", types.ThemeInfo{}, false
	}
	res, cached := r.byMaster[master]
	if !cached {
		res.themePath = masterThemePath(r.src, master)
		if res.themePath != "" && res.themePath != r.primaryPath {
			if data, readErr := r.src.read(res.themePath); readErr == nil {
				res.theme = parseThemeData(data)
				if masterData, mErr := r.src.read(master); mErr == nil {
					res.theme.ColorMap = ParseMasterColorMap(masterData)
				}
				res.ok = true
			}
		}
		r.byMaster[master] = res
	}
	return master, res.themePath, res.theme, res.ok
}

// LayoutThemes returns, for every slide layout of the package whose master
// names a different theme part than the primary master, that layout's own
// theme keyed by layout ID (for example "slideLayout42"). Layouts on the
// primary theme are absent: callers keep the template-level theme for them, so
// a single-theme template is never affected.
func LayoutThemes(zr *zip.Reader) map[string]types.ThemeInfo {
	byName := make(map[string]*zip.File, len(zr.File))
	for _, f := range zr.File {
		byName[f.Name] = f
	}
	r := newLayoutThemeResolver(zipParts{byName})
	var out map[string]types.ThemeInfo
	for _, f := range zr.File {
		rest, ok := strings.CutPrefix(f.Name, "ppt/slideLayouts/slideLayout")
		if !ok || !strings.HasSuffix(rest, ".xml") || strings.Contains(rest, "/") {
			continue
		}
		id := extractLayoutID(f.Name)
		if _, _, theme, differs := r.forLayout(id); differs {
			if out == nil {
				out = map[string]types.ThemeInfo{}
			}
			out[id] = theme
		}
	}
	return out
}
