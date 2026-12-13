package examine

import (
	"fmt"
	"strings"
	"unicode"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/types"
)

// CodeLayoutStaticText is the finding for text a layout or master draws on
// every slide that uses it (a vendor logo word, a confidentiality footer, a
// promotional card). Dotted, so diagnostics.ClassifyCode routes the "layout."
// prefix to the TPL namespace (go-slide-creator-10f0c).
const CodeLayoutStaticText = "LAYOUT.STATIC_TEXT"

// CodeLayoutPlaceholderOffSlide is the finding for a text placeholder whose
// frame lies partly outside the slide, so its text is clipped.
const CodeLayoutPlaceholderOffSlide = "LAYOUT.PLACEHOLDER_OFF_SLIDE"

// maxListedInFinding caps the entries one finding lists in message and details.
const maxListedInFinding = 12

// staticTextDiagnostics reports layouts and masters carrying static text. Marks
// that hold no letter or digit (a decorative quote glyph) are not text an
// audience reads and are skipped. It returns one finding for the template.
func staticTextDiagnostics(layouts []LayoutReport, masters []MasterReport) []diagnostics.Diagnostic {
	var entries []map[string]any
	var lines []string
	add := func(kind, id, name string, shapes []template.StaticTextShape) {
		var texts []string
		for _, sh := range shapes {
			if hasLetterOrDigit(sh.Text) {
				texts = append(texts, sh.Text)
			}
		}
		if len(texts) == 0 {
			return
		}
		entries = append(entries, map[string]any{kind: id, "name": name, "text": texts})
		lines = append(lines, fmt.Sprintf("%s %q: %q", id, name, strings.Join(texts, " | ")))
	}
	for _, m := range masters {
		add("master", m.Name, m.Name, m.StaticText)
	}
	for i := range layouts {
		add("layout", layouts[i].ID, layouts[i].Name, layouts[i].StaticText)
	}
	if len(entries) == 0 {
		return nil
	}
	shown := lines
	if len(shown) > maxListedInFinding {
		shown = append(append([]string{}, shown[:maxListedInFinding]...), fmt.Sprintf("and %d more", len(lines)-maxListedInFinding))
	}
	return []diagnostics.Diagnostic{{
		Code:     CodeLayoutStaticText,
		Severity: diagnostics.SeverityWarning,
		Message: fmt.Sprintf("%d layout(s) or master(s) draw static text on every slide that uses them, whatever the deck says (third-party logos, "+
			"confidentiality footers and promotional cards look like this): %s", len(entries), strings.Join(shown, "; ")),
		Details: map[string]any{"count": len(entries), "parts": capEntries(entries)},
	}}
}

func capEntries(entries []map[string]any) []map[string]any {
	if len(entries) > maxListedInFinding {
		return entries[:maxListedInFinding]
	}
	return entries
}

func hasLetterOrDigit(s string) bool {
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return true
		}
	}
	return false
}

// offSlideDiagnostics reports text placeholders (title, subtitle, body,
// content) whose frame is partly outside the slide by more than 1% of a side,
// and a title wholly outside it (its text cannot be seen). Any other frame
// wholly outside the slide is parked on purpose and a picture, chart
// or table frame may bleed, so neither is judged. One finding for the template.
func offSlideDiagnostics(layouts []types.LayoutMetadata, slideW, slideH int64) []diagnostics.Diagnostic {
	tolW, tolH := slideW/100, slideH/100
	var off []string
	var detail []map[string]any
	for i := range layouts {
		l := &layouts[i]
		for _, ph := range l.Placeholders {
			switch ph.Type {
			case types.PlaceholderTitle, types.PlaceholderSubtitle, types.PlaceholderBody, types.PlaceholderContent:
			default:
				continue
			}
			b := ph.Bounds
			if b.Width <= 0 || b.Height <= 0 {
				continue
			}
			partly := b.X < -tolW || b.Y < -tolH || b.X+b.Width > slideW+tolW || b.Y+b.Height > slideH+tolH
			wholly := b.X+b.Width <= 0 || b.Y+b.Height <= 0 || b.X >= slideW || b.Y >= slideH
			// A title parked wholly off the slide is invisible, so it is judged too;
			// any other frame wholly off the slide is parked on purpose.
			if !partly || (wholly && ph.Type != types.PlaceholderTitle) {
				continue
			}
			off = append(off, fmt.Sprintf("%s %q %s", l.ID, l.Name, ph.ID))
			detail = append(detail, map[string]any{"layout": l.ID, "name": l.Name, "placeholder": ph.ID, "type": string(ph.Type),
				"x_in": round2(inches(b.X)), "y_in": round2(inches(b.Y)), "w_in": round2(inches(b.Width)), "h_in": round2(inches(b.Height))})
		}
	}
	if len(off) == 0 {
		return nil
	}
	shown := off
	if len(shown) > maxListedInFinding {
		shown = append(append([]string{}, shown[:maxListedInFinding]...), fmt.Sprintf("and %d more", len(off)-maxListedInFinding))
	}
	return []diagnostics.Diagnostic{{
		Code:     CodeLayoutPlaceholderOffSlide,
		Severity: diagnostics.SeverityWarning,
		Message: fmt.Sprintf("%d text placeholder(s) extend beyond the %.2fin x %.2fin slide, so their text is clipped on the slide: %s",
			len(off), inches(slideW), inches(slideH), strings.Join(shown, "; ")),
		Details: map[string]any{"count": len(off), "placeholders": detailCap(detail)},
	}}
}

func detailCap(d []map[string]any) []map[string]any {
	if len(d) > maxListedInFinding {
		return d[:maxListedInFinding]
	}
	return d
}
