package onboard

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"

	"github.com/sebahrens/json2pptx/internal/types"
)

// PageOptions sizes the PNG contact-sheet pages. Zero values take defaults:
// three layouts per row, 520 px thumbnails, pages at most 1250 px tall.
type PageOptions struct {
	// BaseDir resolves the relative Sheet.Previews paths.
	BaseDir string
	Cols    int
	CellW   int
	MaxH    int
}

const (
	pageGap      = 16
	pageTitleH   = 40
	headingH     = 34
	captionLines = 3
	lineH        = 16
	labelH       = 14
)

type pageFaces struct{ label, caption, bold, heading font.Face }

var (
	facesOnce sync.Once
	faces     pageFaces
	facesErr  error
)

func loadFaces() (pageFaces, error) {
	facesOnce.Do(func() {
		reg, err := opentype.Parse(goregular.TTF)
		if err != nil {
			facesErr = err
			return
		}
		bold, err := opentype.Parse(gobold.TTF)
		if err != nil {
			facesErr = err
			return
		}
		mk := func(f *opentype.Font, size float64) font.Face {
			face, e := opentype.NewFace(f, &opentype.FaceOptions{Size: size, DPI: 72, Hinting: font.HintingFull})
			if e != nil && facesErr == nil {
				facesErr = e
			}
			return face
		}
		faces = pageFaces{label: mk(reg, 10), caption: mk(reg, 12), bold: mk(bold, 13), heading: mk(bold, 17)}
	})
	return faces, facesErr
}

type pageRow struct {
	heading string
	ids     []string
}

func (r pageRow) height(cellH int) int {
	if r.heading != "" {
		return headingH
	}
	return cellH + pageGap
}

// RenderPages composes the contact sheet as PNG pages in dir (sheet-01.png,
// ...): every layout's thumbnail (the rendered preview, or a blank slide when
// there is none) with each slot outlined and labelled "name idx N", grouped by
// family, paged so a template with many layouts stays legible. It returns the
// page file names relative to dir. It needs no external renderer.
func (s Sheet) RenderPages(dir string, opts PageOptions) ([]string, error) {
	fc, err := loadFaces()
	if err != nil {
		return nil, fmt.Errorf("load sheet fonts: %w", err)
	}
	cols, cellW, maxH := opts.Cols, opts.CellW, opts.MaxH
	if cols <= 0 {
		cols = 3
	}
	if cellW <= 0 {
		cellW = 520
	}
	if maxH <= 0 {
		maxH = 1250
	}
	sw, sh := s.dims()
	thumbH := int(float64(cellW) * sh / sw)
	if thumbH < 1 {
		thumbH = 1
	}
	cellH := thumbH + captionLines*lineH + 8
	pageW := cols*cellW + (cols+1)*pageGap

	pages := s.planPages(cols, cellH, maxH)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	name := s.Draft.Template
	if name == "" {
		name = "template"
	}
	var out []string
	for pi, prs := range pages {
		h := pageTitleH
		for _, r := range prs {
			h += r.height(cellH)
		}
		img := image.NewRGBA(image.Rect(0, 0, pageW, h))
		draw.Draw(img, img.Bounds(), image.NewUniform(color.RGBA{0xf6, 0xf8, 0xfa, 0xff}), image.Point{}, draw.Src)
		drawText(img, fc.heading, pageGap, 27, color.RGBA{0x1f, 0x23, 0x28, 0xff},
			fmt.Sprintf("Layout catalog: %s - page %d of %d - %d layouts", name, pi+1, len(pages), s.Draft.LayoutCount), pageW-2*pageGap)
		y := pageTitleH
		for _, r := range prs {
			if r.heading != "" {
				drawText(img, fc.bold, pageGap, y+22, color.RGBA{0x1f, 0x23, 0x28, 0xff}, r.heading, pageW-2*pageGap)
				hr := image.Rect(pageGap, y+headingH-4, pageW-pageGap, y+headingH-3)
				draw.Draw(img, hr, image.NewUniform(color.RGBA{0xd0, 0xd7, 0xde, 0xff}), image.Point{}, draw.Src)
				y += headingH
				continue
			}
			for ci, id := range r.ids {
				s.drawCell(img, fc, opts.BaseDir, id, pageGap+ci*(cellW+pageGap), y, cellW, thumbH)
			}
			y += cellH + pageGap
		}
		fn := fmt.Sprintf("sheet-%02d.png", pi+1)
		if err := writePNG(filepath.Join(dir, fn), img); err != nil {
			return out, err
		}
		out = append(out, fn)
	}
	return out, nil
}

// planPages groups the layouts into rows and the rows into pages.
func (s Sheet) planPages(cols, cellH, maxH int) [][]pageRow {
	// Rows: one heading row per group, then the group's layouts in rows of cols.
	var rows []pageRow
	// Single-role groups would each take a heading row and a mostly empty
	// row, so the role groups share one heading (every caption names its role).
	var groups []sheetGroup
	for _, g := range s.groups() {
		if strings.HasPrefix(g.title, "Role: ") && len(groups) > 0 && strings.HasPrefix(groups[len(groups)-1].title, "Roles") {
			groups[len(groups)-1].ids = append(groups[len(groups)-1].ids, g.ids...)
			continue
		}
		if strings.HasPrefix(g.title, "Role: ") {
			g.title = "Roles (layouts without a family)"
		}
		groups = append(groups, g)
	}
	for _, g := range groups {
		if len(g.ids) == 0 {
			continue
		}
		rows = append(rows, pageRow{heading: fmt.Sprintf("%s (%d)", g.title, len(g.ids))})
		for i := 0; i < len(g.ids); i += cols {
			rows = append(rows, pageRow{ids: g.ids[i:min(i+cols, len(g.ids))]})
		}
	}
	// Page breaks: a heading never ends a page.
	var pages [][]pageRow
	var cur []pageRow
	used := pageTitleH
	for i, r := range rows {
		need := r.height(cellH)
		if r.heading != "" && i+1 < len(rows) {
			need += rows[i+1].height(cellH)
		}
		if len(cur) > 0 && used+need > maxH {
			pages = append(pages, cur)
			cur, used = nil, pageTitleH
		}
		cur = append(cur, r)
		used += r.height(cellH)
	}
	if len(cur) > 0 {
		pages = append(pages, cur)
	}
	return pages
}

func writePNG(path string, img image.Image) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	if err := png.Encode(f, img); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

func (s Sheet) drawCell(img *image.RGBA, fc pageFaces, base, id string, x, y, w, h int) {
	thumb := image.Rect(x, y, x+w, y+h)
	draw.Draw(img, thumb, image.NewUniform(color.White), image.Point{}, draw.Src)
	if rel := s.Previews[id]; rel != "" {
		if src := loadPNG(filepath.Join(base, filepath.FromSlash(rel))); src != nil {
			xdraw.CatmullRom.Scale(img, thumb, src, src.Bounds(), xdraw.Src, nil)
		}
	}
	issues := s.issues(id)
	border := color.RGBA{0xd0, 0xd7, 0xde, 0xff}
	if len(issues) > 0 {
		border = color.RGBA{0xbf, 0x87, 0x00, 0xff}
	}
	strokeRect(img, thumb.Inset(-1), border, 1)

	if l := s.layout(id); l != nil {
		s.drawSlots(img, fc, l, thumb)
	}

	title, _ := s.caption(id)
	e := s.entry(id)
	hint := s.Draft.LayoutHints[e.Key]
	ink := color.RGBA{0x1f, 0x23, 0x28, 0xff}
	grey := color.RGBA{0x65, 0x6d, 0x76, 0xff}
	amber := color.RGBA{0x9a, 0x67, 0x00, 0xff}
	cy := y + h + lineH
	drawText(img, fc.bold, x, cy, ink, title, w)
	line2 := []string{id}
	if len(hint.Aliases) > 0 {
		line2 = append(line2, "alias "+strings.Join(hint.Aliases, ","))
	}
	if e.Family != "" {
		line2 = append(line2, "family "+e.Family)
	}
	drawText(img, fc.caption, x, cy+lineH, grey, strings.Join(line2, " | "), w)
	line3 := []string{fmt.Sprintf("confidence %.2f", e.Confidence)}
	if e.Role != "" {
		line3 = append(line3, e.Role)
	}
	c3 := grey
	if len(issues) > 0 {
		line3 = append(line3, "REVIEW: "+issues[0])
		c3 = amber
	}
	drawText(img, fc.caption, x, cy+2*lineH, c3, strings.Join(line3, " | "), w)
}

// drawSlots outlines every slot and labels it.
func (s Sheet) drawSlots(img *image.RGBA, fc pageFaces, l *types.LayoutMetadata, thumb image.Rectangle) {
	for _, sl := range s.placeSlots(fc, l, thumb) {
		fillRect(img, sl.box, sl.col, 28)
		strokeRect(img, sl.box, sl.col, 2)
		fillRect(img, sl.label, color.RGBA{0xff, 0xff, 0xff, 0xff}, 235)
		strokeRect(img, sl.label, sl.col, 1)
		drawText(img, fc.label, sl.label.Min.X+3, sl.label.Max.Y-4, sl.col, sl.text, sl.label.Dx()-4)
	}
}

// slotDraw is one outlined slot and where its label sits.
type slotDraw struct {
	box, label image.Rectangle
	col        color.RGBA
	text       string
}

// placeSlots computes the slot outlines (in thumb pixels) and their labels.
// Labels are pushed down until they no longer overlap an earlier label, so
// crowded layouts stay legible.
func (s Sheet) placeSlots(fc pageFaces, l *types.LayoutMetadata, thumb image.Rectangle) []slotDraw {
	sw, sh := s.dims()
	sx, sy := float64(thumb.Dx())/sw, float64(thumb.Dy())/sh
	names := s.slotLabels(l)
	phs := append([]types.PlaceholderInfo(nil), l.Placeholders...)
	sort.SliceStable(phs, func(i, j int) bool {
		if phs[i].Bounds.Y != phs[j].Bounds.Y {
			return phs[i].Bounds.Y < phs[j].Bounds.Y
		}
		return phs[i].Bounds.X < phs[j].Bounds.X
	})
	var placed []image.Rectangle
	var out []slotDraw
	for _, ph := range phs {
		if ph.Bounds.Width <= 0 || ph.Bounds.Height <= 0 {
			continue
		}
		px := thumb.Min.X + int(float64(ph.Bounds.X)/types.EMUPerPoint*sx)
		py := thumb.Min.Y + int(float64(ph.Bounds.Y)/types.EMUPerPoint*sy)
		pw := max(int(float64(ph.Bounds.Width)/types.EMUPerPoint*sx), 2)
		pht := max(int(float64(ph.Bounds.Height)/types.EMUPerPoint*sy), 2)
		r := image.Rect(px, py, px+pw, py+pht).Intersect(thumb)
		if r.Empty() {
			continue
		}
		label := fmt.Sprintf("%s idx %d", ph.ID, ph.Index)
		if n := names[ph.Index]; n != "" && n != ph.ID {
			label = fmt.Sprintf("%s idx %d [%s]", n, ph.Index, ph.ID)
		}
		lw := min(font.MeasureString(fc.label, label).Ceil()+6, thumb.Dx())
		lr := image.Rect(r.Min.X, r.Min.Y, r.Min.X+lw, r.Min.Y+labelH)
		for tries := 0; tries < 12 && overlaps(lr, placed); tries++ {
			lr = lr.Add(image.Pt(0, labelH))
		}
		if lr.Max.X > thumb.Max.X {
			lr = lr.Add(image.Pt(thumb.Max.X-lr.Max.X, 0))
		}
		if lr.Max.Y > thumb.Max.Y {
			lr = lr.Add(image.Pt(0, thumb.Max.Y-lr.Max.Y))
		}
		placed = append(placed, lr)
		out = append(out, slotDraw{box: r, label: lr, col: hexColor(typeColor[ph.Type]), text: label})
	}
	return out
}

func overlaps(r image.Rectangle, others []image.Rectangle) bool {
	for _, o := range others {
		if r.Overlaps(o) {
			return true
		}
	}
	return false
}

func hexColor(h string) color.RGBA {
	c := color.RGBA{0x8c, 0x95, 0x9f, 0xff}
	if len(h) == 7 && h[0] == '#' {
		var r, g, b uint8
		if _, err := fmt.Sscanf(h[1:], "%02x%02x%02x", &r, &g, &b); err == nil {
			c = color.RGBA{r, g, b, 0xff}
		}
	}
	return c
}

func loadPNG(path string) image.Image {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer func() { _ = f.Close() }()
	img, err := png.Decode(f)
	if err != nil {
		return nil
	}
	return img
}

// fillRect blends col over r at alpha a (0-255).
func fillRect(img *image.RGBA, r image.Rectangle, col color.RGBA, a uint8) {
	draw.DrawMask(img, r, image.NewUniform(col), image.Point{}, image.NewUniform(color.Alpha{a}), image.Point{}, draw.Over)
}

func strokeRect(img *image.RGBA, r image.Rectangle, col color.RGBA, t int) {
	u := image.NewUniform(col)
	draw.Draw(img, image.Rect(r.Min.X, r.Min.Y, r.Max.X, r.Min.Y+t).Intersect(img.Bounds()), u, image.Point{}, draw.Src)
	draw.Draw(img, image.Rect(r.Min.X, r.Max.Y-t, r.Max.X, r.Max.Y).Intersect(img.Bounds()), u, image.Point{}, draw.Src)
	draw.Draw(img, image.Rect(r.Min.X, r.Min.Y, r.Min.X+t, r.Max.Y).Intersect(img.Bounds()), u, image.Point{}, draw.Src)
	draw.Draw(img, image.Rect(r.Max.X-t, r.Min.Y, r.Max.X, r.Max.Y).Intersect(img.Bounds()), u, image.Point{}, draw.Src)
}

// drawText draws s with its baseline at y, truncated with "..." to maxW pixels.
func drawText(img *image.RGBA, face font.Face, x, y int, col color.RGBA, s string, maxW int) {
	if maxW > 0 && font.MeasureString(face, s).Ceil() > maxW {
		rs := []rune(s)
		for len(rs) > 1 && font.MeasureString(face, string(rs)+"...").Ceil() > maxW {
			rs = rs[:len(rs)-1]
		}
		s = string(rs) + "..."
	}
	d := font.Drawer{Dst: img, Src: image.NewUniform(col), Face: face, Dot: fixed.P(x, y)}
	d.DrawString(s)
}
