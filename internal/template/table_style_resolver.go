package template

import (
	"regexp"

	"github.com/sebahrens/json2pptx/internal/types"
)

// TableStyleHeader describes the header row (firstRow) a table style draws.
// Fill and Text are plain scheme colour names ("accent1", "lt1"); a value that
// carries colour modifiers or is not a scheme colour is left empty, so a
// caller only reasons about colours it can resolve exactly.
type TableStyleHeader struct {
	HasFirstRow bool   // the style defines a firstRow at all
	Fill        string // solid scheme fill of the header, "" when none or modified
	Text        string // scheme colour of the header text, "" when unset
	// TotalFill and TotalText are the same for the style's lastRow (totals row).
	TotalFill, TotalText string
	// BodyText is the scheme colour of the body text (wholeTbl tcTxStyle), and
	// BodyFills the solid fills the body rows are drawn on (wholeTbl and the
	// first band), each as its <a:solidFill> XML so colour modifiers survive
	// (go-slide-creator-ijyao). Empty when the style draws none.
	BodyText  string
	BodyFills []string
}

var (
	styleFirstRowRe = regexp.MustCompile(`(?s)<a:firstRow>(.*?)</a:firstRow>`)
	styleLastRowRe  = regexp.MustCompile(`(?s)<a:lastRow>(.*?)</a:lastRow>`)
	styleTextRe     = regexp.MustCompile(`(?s)<a:tcTxStyle[^>]*>.*?</a:fontRef>\s*<a:schemeClr val="([A-Za-z0-9]+)"\s*/>`)
	styleWholeRe    = regexp.MustCompile(`(?s)<a:wholeTbl>(.*?)</a:wholeTbl>`)
	styleBand1HRe   = regexp.MustCompile(`(?s)<a:band1H>(.*?)</a:band1H>`)
	styleSolidRe    = regexp.MustCompile(`(?s)<a:fill>\s*(<a:solidFill>.*?</a:solidFill>)\s*</a:fill>`)
	styleFillRe     = regexp.MustCompile(`(?s)<a:fill>\s*<a:solidFill>\s*<a:schemeClr val="([A-Za-z0-9]+)"\s*/>\s*</a:solidFill>`)
)

func parseTableStyleHeader(inner string) TableStyleHeader {
	var h TableStyleHeader
	if lr := styleLastRowRe.FindStringSubmatch(inner); lr != nil {
		h.TotalFill, h.TotalText = styleRowColors(lr[1])
	}
	h.BodyText, h.BodyFills = styleBodyColors(inner)
	m := styleFirstRowRe.FindStringSubmatch(inner)
	if m == nil {
		return h
	}
	h.HasFirstRow = true
	h.Fill, h.Text = styleRowColors(m[1])
	return h
}

// styleBodyColors reads the body text colour and the solid fills of the body
// rows (the whole-table fill and the first band) of a style.
func styleBodyColors(inner string) (text string, fills []string) {
	if w := styleWholeRe.FindStringSubmatch(inner); w != nil {
		if t := styleTextRe.FindStringSubmatch(w[1]); t != nil {
			text = t[1]
		}
		if f := styleSolidRe.FindStringSubmatch(w[1]); f != nil {
			fills = append(fills, f[1])
		}
	}
	if b := styleBand1HRe.FindStringSubmatch(inner); b != nil {
		if f := styleSolidRe.FindStringSubmatch(b[1]); f != nil {
			fills = append(fills, f[1])
		}
	}
	return text, fills
}

// styleRowColors reads the plain scheme fill and text colour of one banded row.
func styleRowColors(row string) (fill, text string) {
	if t := styleTextRe.FindStringSubmatch(row); t != nil {
		text = t[1]
	}
	if f := styleFillRe.FindStringSubmatch(row); f != nil {
		fill = f[1]
	}
	return fill, text
}

// TableStyleHeader returns the header row a declared table style draws, and
// false when the template does not declare the style.
func (r *Reader) TableStyleHeader(id string) (TableStyleHeader, bool) {
	if r.tblStyles == nil {
		r.tblStyles = newTableStyleIndex(r)
	}
	id = r.tblStyles.canonicalID(id)
	h, ok := r.tblStyles.headers[id]
	return h, ok
}

// TemplateDefaultSentinel is the magic value that JSON authors write as
// style_id to opt into the template's declared default table style.
const TemplateDefaultSentinel = "@template-default"

// ResolveTableStyleID maps an authored style_id to the OOXML GUID that should
// be written into <a:tableStyleId>.
//
// Resolution rules:
//   - "@template-default" → declared default from tableStyles.xml def attr,
//     falling back to types.DefaultTableStyleID if the template has none.
//   - "{GUID}" present in the template's index → declared spelling (case-insensitive).
//   - Non-empty but unresolvable → returned verbatim so downstream can warn.
//   - "" → the same default as "@template-default".
func (r *Reader) ResolveTableStyleID(authored string) string {
	if r.tblStyles == nil {
		r.tblStyles = newTableStyleIndex(r)
	}

	if authored == "" || authored == TemplateDefaultSentinel {
		if guid, ok := r.tblStyles.declaredDefault(); ok {
			return r.tblStyles.canonicalID(guid)
		}
		return types.DefaultTableStyleID
	}

	// GUID-shaped or arbitrary value: return as-is.
	// The index validates that declared GUIDs exist, but we don't reject
	// unknown values — they may still render correctly in PowerPoint.
	return r.tblStyles.canonicalID(authored)
}

// HasTableStyleDefinition reports whether a GUID has a non-empty tblStyle
// body in this template. A def attribute or empty portability stub alone
// cannot style a rendered table.
func (r *Reader) HasTableStyleDefinition(id string) bool {
	if r.tblStyles == nil {
		r.tblStyles = newTableStyleIndex(r)
	}
	return r.tblStyles.hasDefinition(id)
}
