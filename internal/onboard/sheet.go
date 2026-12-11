package onboard

import (
	"fmt"
	"html"
	"sort"
	"strings"

	"github.com/sebahrens/json2pptx/internal/types"
)

// Sheet is the data of a contact sheet: every layout of a draft with each slot
// outlined and labelled, grouped by family.
type Sheet struct {
	Draft   *Draft
	Layouts []types.LayoutMetadata
	// SlideW / SlideH are the slide size in EMU (0 = 16:9).
	SlideW, SlideH int64
	// Previews maps a layout id to a PNG path relative to the sheet; a layout
	// without one is drawn as a wireframe.
	Previews map[string]string
	// PreviewFailed maps a layout id to why its preview could not be rendered.
	PreviewFailed map[string]string
	// Note is shown at the top, e.g. that no renderer was available.
	Note string
	// Pages are the PNG contact-sheet pages (see RenderPages), relative to the
	// sheet; the HTML and Markdown index link them.
	Pages []string
}

type sheetGroup struct {
	title string
	ids   []string
}

func (s Sheet) dims() (w, h float64) {
	sw, sh := s.SlideW, s.SlideH
	if sw <= 0 || sh <= 0 {
		sw, sh = 12192000, 6858000
	}
	return float64(sw) / types.EMUPerPoint, float64(sh) / types.EMUPerPoint
}

func (s Sheet) layout(id string) *types.LayoutMetadata {
	for i := range s.Layouts {
		if s.Layouts[i].ID == id {
			return &s.Layouts[i]
		}
	}
	return nil
}

func (s Sheet) entry(id string) Entry {
	for _, e := range s.Draft.Entries {
		if e.LayoutID == id {
			return e
		}
	}
	return Entry{}
}

// groups orders the layouts: one group per family, then the layouts without
// one by canonical role, then the unclassified.
func (s Sheet) groups() []sheetGroup {
	var out []sheetGroup
	inFamily := map[string]bool{}
	for _, f := range s.Draft.Families {
		g := sheetGroup{title: "Family: " + f.Name}
		g.ids = append(g.ids, f.Base)
		for _, m := range f.Members {
			if m != f.Base {
				g.ids = append(g.ids, m)
			}
		}
		for _, id := range g.ids {
			inFamily[id] = true
		}
		out = append(out, g)
	}
	unclassified := map[string]bool{}
	for _, u := range s.Draft.Unclassified {
		unclassified[u.LayoutID] = true
	}
	byRole := map[string][]string{}
	var roles []string
	for _, e := range s.Draft.Entries {
		if inFamily[e.LayoutID] || unclassified[e.LayoutID] {
			continue
		}
		role := e.Role
		if role == "" {
			role = "Other"
		}
		if _, ok := byRole[role]; !ok {
			roles = append(roles, role)
		}
		byRole[role] = append(byRole[role], e.LayoutID)
	}
	sort.Strings(roles)
	for _, r := range roles {
		out = append(out, sheetGroup{title: "Role: " + r, ids: byRole[r]})
	}
	if len(unclassified) > 0 {
		g := sheetGroup{title: "Unclassified (needs a person)"}
		for _, e := range s.Draft.Entries {
			if unclassified[e.LayoutID] {
				g.ids = append(g.ids, e.LayoutID)
			}
		}
		out = append(out, g)
	}
	return out
}

// slotLabels names a layout's slots: the catalog's slot name by idx.
func (s Sheet) slotLabels(l *types.LayoutMetadata) map[int]string {
	out := map[int]string{}
	e := s.entry(l.ID)
	for name, sl := range s.Draft.LayoutHints[e.Key].Slots {
		out[sl.Idx] = name
	}
	return out
}

var typeColor = map[types.PlaceholderType]string{
	types.PlaceholderTitle: "#1f6feb", types.PlaceholderSubtitle: "#0969da", types.PlaceholderBody: "#1a7f37",
	types.PlaceholderContent: "#1a7f37", types.PlaceholderImage: "#bf3989", types.PlaceholderChart: "#9a6700",
	types.PlaceholderTable: "#9a6700", types.PlaceholderOther: "#8c959f",
}

// LayoutSVG draws one layout: the rendered preview when there is one, with
// every slot outlined and labelled "name - idx N - id".
func (s Sheet) LayoutSVG(id string) string {
	l := s.layout(id)
	if l == nil {
		return ""
	}
	w, h := s.dims()
	labels := s.slotLabels(l)
	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink" viewBox="0 0 %.0f %.0f" class="layout">`, w, h)
	fmt.Fprintf(&b, `<rect width="%.0f" height="%.0f" fill="#fff" stroke="#d0d7de"/>`, w, h)
	if p := s.Previews[id]; p != "" {
		fmt.Fprintf(&b, `<image href="%s" xlink:href="%s" width="%.0f" height="%.0f"/>`, html.EscapeString(p), html.EscapeString(p), w, h)
	}
	for _, ph := range l.Placeholders {
		x, y := float64(ph.Bounds.X)/types.EMUPerPoint, float64(ph.Bounds.Y)/types.EMUPerPoint
		pw, phh := float64(ph.Bounds.Width)/types.EMUPerPoint, float64(ph.Bounds.Height)/types.EMUPerPoint
		if pw <= 0 || phh <= 0 {
			continue
		}
		color := typeColor[ph.Type]
		if color == "" {
			color = "#8c959f"
		}
		name := labels[ph.Index]
		label := fmt.Sprintf("%s · idx %d", ph.ID, ph.Index)
		if name != "" && name != ph.ID {
			label = fmt.Sprintf("%s · idx %d · %s", name, ph.Index, ph.ID)
		}
		fs := min(14.0, max(phh/3, 7))
		fmt.Fprintf(&b, `<g><rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" fill="%s" fill-opacity="0.08" stroke="%s" stroke-width="1.5" stroke-dasharray="4 2"/>`, x, y, pw, phh, color, color)
		fmt.Fprintf(&b, `<text x="%.1f" y="%.1f" font-size="%.1f" font-family="sans-serif" fill="%s" stroke="#fff" stroke-width="3" paint-order="stroke">%s</text></g>`,
			x+3, y+fs+1, fs, color, html.EscapeString(label))
	}
	b.WriteString(`</svg>`)
	return b.String()
}

func (s Sheet) caption(id string) (title, meta string) {
	e := s.entry(id)
	title = e.Name
	if title == "" {
		title = id
	}
	h := s.Draft.LayoutHints[e.Key]
	m := []string{id}
	if e.Role != "" {
		m = append(m, e.Role)
	}
	m = append(m, fmt.Sprintf("confidence %.2f", e.Confidence), e.Status)
	if len(h.Aliases) > 0 {
		m = append(m, "alias "+strings.Join(h.Aliases, ", "))
	}
	if h.VariantOf != "" {
		m = append(m, "variant of "+h.VariantOf)
	}
	if h.Selection != "" {
		m = append(m, "selection "+h.Selection)
	}
	if h.Kind != "" {
		m = append(m, "kind "+h.Kind)
	}
	return title, strings.Join(m, " | ")
}

func (s Sheet) issues(id string) []string {
	var out []string
	for _, r := range append(append([]ReviewItem(nil), s.Draft.Review...), s.Draft.Unclassified...) {
		if r.LayoutID == id {
			out = append(out, r.Reason)
		}
	}
	if why := s.PreviewFailed[id]; why != "" {
		out = append(out, "preview failed: "+why)
	}
	return out
}

// HTML renders the contact sheet as one page (previews are referenced by
// relative path).
func (s Sheet) HTML() string {
	var b strings.Builder
	name := s.Draft.Template
	if name == "" {
		name = "template"
	}
	fmt.Fprintf(&b, "<!DOCTYPE html>\n<html lang=\"en\"><head><meta charset=\"utf-8\"><title>Layout catalog: %s</title>\n", html.EscapeString(name))
	b.WriteString(`<style>body{font:14px/1.4 system-ui,sans-serif;margin:24px;color:#1f2328}h1{margin:0 0 4px}h2{margin:32px 0 8px;border-bottom:1px solid #d0d7de}` +
		`.grid{display:grid;grid-template-columns:repeat(auto-fill,minmax(420px,1fr));gap:16px}.card{border:1px solid #d0d7de;border-radius:6px;padding:8px}` +
		`.card.flag{border-color:#bf8700;background:#fff8c5}.meta{color:#656d76;font-size:12px}.issue{color:#9a6700;font-size:12px;margin:2px 0}.note{background:#ddf4ff;padding:8px;border-radius:6px}` +
		`svg.layout{width:100%;height:auto;display:block;margin-bottom:6px}</style></head><body>` + "\n")
	fmt.Fprintf(&b, "<h1>Layout catalog: %s</h1>\n", html.EscapeString(name))
	fmt.Fprintf(&b, "<p>%d layouts, %d need review, %d unclassified. Slots are outlined and labelled <code>name · idx N · placeholder id</code>.</p>\n",
		s.Draft.LayoutCount, len(s.Draft.Review), len(s.Draft.Unclassified))
	if s.Note != "" {
		fmt.Fprintf(&b, "<p class=\"note\">%s</p>\n", html.EscapeString(s.Note))
	}
	if !s.Draft.Drift.Empty() {
		fmt.Fprintf(&b, "<p class=\"note\">Drift since the last run: %d added, %d removed, %d changed.</p>\n",
			len(s.Draft.Drift.Added), len(s.Draft.Drift.Removed), len(s.Draft.Drift.Changed))
	}
	if len(s.Pages) > 0 {
		b.WriteString("<p>PNG pages:")
		for _, p := range s.Pages {
			fmt.Fprintf(&b, " <a href=\"%s\">%s</a>", html.EscapeString(p), html.EscapeString(p))
		}
		b.WriteString("</p>\n")
	}
	for _, g := range s.groups() {
		fmt.Fprintf(&b, "<h2>%s (%d)</h2>\n<div class=\"grid\">\n", html.EscapeString(g.title), len(g.ids))
		for _, id := range g.ids {
			title, meta := s.caption(id)
			issues := s.issues(id)
			cls := "card"
			if len(issues) > 0 {
				cls += " flag"
			}
			fmt.Fprintf(&b, "<div class=\"%s\" id=\"%s\">%s<strong>%s</strong><div class=\"meta\">%s</div>", cls, html.EscapeString(id), s.LayoutSVG(id), html.EscapeString(title), html.EscapeString(meta))
			for _, is := range issues {
				fmt.Fprintf(&b, "<div class=\"issue\">review: %s</div>", html.EscapeString(is))
			}
			b.WriteString("</div>\n")
		}
		b.WriteString("</div>\n")
	}
	b.WriteString("</body></html>\n")
	return b.String()
}

// Markdown renders the index: one section per group, one table row per layout
// with its slots, plus the drift list.
func (s Sheet) Markdown() string {
	var b strings.Builder
	name := s.Draft.Template
	if name == "" {
		name = "template"
	}
	fmt.Fprintf(&b, "# Layout catalog: %s\n\n%d layouts, %d need review, %d unclassified.\n\n",
		name, s.Draft.LayoutCount, len(s.Draft.Review), len(s.Draft.Unclassified))
	if s.Note != "" {
		fmt.Fprintf(&b, "> %s\n\n", s.Note)
	}
	if len(s.Pages) > 0 {
		b.WriteString("## Contact sheet pages\n\n")
		for _, p := range s.Pages {
			fmt.Fprintf(&b, "- [%s](%s)\n", p, p)
		}
		b.WriteString("\n")
	}
	if !s.Draft.Drift.Empty() {
		b.WriteString("## Drift since the last run\n\n")
		for _, kv := range []struct {
			n string
			v []string
		}{{"Added", s.Draft.Drift.Added}, {"Removed", s.Draft.Drift.Removed}, {"Changed", s.Draft.Drift.Changed}} {
			for _, v := range kv.v {
				fmt.Fprintf(&b, "- %s: %s\n", kv.n, v)
			}
		}
		b.WriteString("\n")
	}
	for _, g := range s.groups() {
		fmt.Fprintf(&b, "## %s\n\n| Layout | Id | Confidence | Slots | Notes |\n|---|---|---|---|---|\n", g.title)
		for _, id := range g.ids {
			title, _ := s.caption(id)
			e := s.entry(id)
			var slots []string
			if l := s.layout(id); l != nil {
				labels := s.slotLabels(l)
				for _, ph := range l.Placeholders {
					if n := labels[ph.Index]; n != "" {
						slots = append(slots, fmt.Sprintf("%s (idx %d)", n, ph.Index))
					}
				}
			}
			fmt.Fprintf(&b, "| %s | %s | %.2f | %s | %s |\n", mdEsc(title), id, e.Confidence, mdEsc(strings.Join(slots, ", ")), mdEsc(strings.Join(s.issues(id), "; ")))
		}
		b.WriteString("\n")
	}
	return b.String()
}

func mdEsc(s string) string { return strings.ReplaceAll(strings.ReplaceAll(s, "|", "\\|"), "\n", " ") }
