package template

import (
	"archive/zip"
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/testutil"
	"github.com/sebahrens/json2pptx/internal/types"
)

// TestChromeFrameGoldenGeometryBundledTemplates is the golden geometry check
// for go-slide-creator-7m9v: on every bundled template, the takeaway band starts at the body placeholder's x (±1
// EMU), spans the body column, and never overlaps the footer placeholders.
func TestChromeFrameGoldenGeometryBundledTemplates(t *testing.T) {
	for _, name := range testutil.AllBuiltinTemplateNames() {
		t.Run(name, func(t *testing.T) {
			r, err := OpenTemplate(filepath.Join("..", "..", "templates", name+".pptx"))
			if err != nil {
				t.Fatalf("OpenTemplate: %v", err)
			}
			defer func() { _ = r.Close() }()
			p, err := BuildProfile(r)
			if err != nil {
				t.Fatalf("BuildProfile: %v", err)
			}
			if len(p.Geometry) != len(p.Layouts) {
				t.Fatalf("geometry entries = %d, want one per layout (%d)", len(p.Geometry), len(p.Layouts))
			}
			ref := p.ReferenceLayout()
			if ref == nil {
				t.Fatal("no One Content reference layout")
			}
			body := findBody(ref)
			if body == nil {
				t.Fatalf("reference layout %s has no body placeholder", ref.ID)
			}
			frame := p.ChromeFrame(ref.ID, true, true)
			if !frame.Fits || frame.Basis != ChromeBasisLayout {
				t.Fatalf("frame fits=%v basis=%q", frame.Fits, frame.Basis)
			}
			// midnight-blue's full-height accent bar and stripe sit inside the
			// left margin: the column clears them by the right-hand margin
			// (stripe end 396000 + 838200), go-slide-creator-oa0ru.
			// studio-rail's full-height side rail (band 0..1828800 plus a
			// 54864 rule) is cleared the same way: rule end 1883664 plus the
			// 579120 right-hand margin.
			wantLeft := body.Bounds.X
			switch name {
			case "midnight-blue":
				wantLeft = 1234200
			case "studio-rail":
				wantLeft = 2462784
			}
			if d := frame.Takeaway.X - wantLeft; d < -1 || d > 1 {
				t.Errorf("takeaway x = %d, want %d (±1)", frame.Takeaway.X, wantLeft)
			}
			if gap := frame.Source.Y - frame.Takeaway.Bottom(); gap < 12*12700 {
				t.Errorf("takeaway-to-source gap = %d EMU, want at least 12pt", gap)
			}
			if d := frame.Takeaway.X + frame.Takeaway.CX - (body.Bounds.X + body.Bounds.Width); d < -1 || d > 1 {
				t.Errorf("takeaway right = %d, want body right %d", frame.Takeaway.X+frame.Takeaway.CX, body.Bounds.X+body.Bounds.Width)
			}
			if len(ref.FooterRegions) == 0 {
				t.Fatal("expected resolved footer regions from the master")
			}
			for _, band := range []ChromeRect{frame.Takeaway, frame.Source} {
				for _, fr := range ref.FooterRegions {
					if rectsOverlap(band, ChromeRect{X: fr.X, Y: fr.Y, CX: fr.Width, CY: fr.Height}) {
						t.Errorf("band %+v overlaps %s footer %+v", band, fr.Type, fr)
					}
				}
			}
			if frame.Takeaway.Bottom() > frame.Source.Y {
				t.Errorf("takeaway %+v overlaps source %+v", frame.Takeaway, frame.Source)
			}
			if frame.Content.Bottom() > frame.Takeaway.Y {
				t.Errorf("content %+v overlaps takeaway %+v", frame.Content, frame.Takeaway)
			}
		})
	}
}

func TestResolveChromeFrameExcludesOpaqueSideArtwork(t *testing.T) {
	layout := &types.LayoutMetadata{
		Placeholders: []types.PlaceholderInfo{{Type: types.PlaceholderBody, Bounds: types.BoundingBox{X: 792164, Y: 2051050, Width: 10961222, Height: 3692525}}},
		DecorRegions: []types.DecorRegion{{Source: "master", Name: "synthetic opaque disc", X: 0, Y: 1898247, Width: 2079706, Height: 4140000}},
	}
	for _, bands := range []bool{false, true} {
		frame := ResolveChromeFrame(layout, nil, 12192000, 6858000, bands, bands)
		if frame.Content.X <= 2079706 || (bands && frame.Takeaway.X <= 2079706) {
			t.Fatalf("opaque side artwork overlaps content or takeaway: %+v", frame)
		}
	}
}

func TestResolveChromeFrameAcrossAspectRatios(t *testing.T) {
	for _, tc := range []struct {
		name string
		w, h int64
	}{
		{"four-three", 9144000, 6858000},
		{"wide", 12192000, 6858000},
		{"ultrawide", 16000000, 6000000},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := ResolveChromeFrame(nil, nil, tc.w, tc.h, true, true)
			// A bare hasTakeaway reserves the one-line band: the two-line
			// band (7.5% of the slide height) less one 17pt line.
			if want := max(tc.h*750/10000, 300000) - 17*12700; f.Takeaway.CY != want {
				t.Errorf("one-line takeaway band = %.1fpt, want %.1fpt", float64(f.Takeaway.CY)/12700, float64(want)/12700)
			}
			for name, r := range map[string]ChromeRect{"content": f.Content, "takeaway": f.Takeaway, "source": f.Source} {
				if r.X < 0 || r.Y < 0 || r.CX < 0 || r.CY < 0 || r.X+r.CX > tc.w || r.Y+r.CY > tc.h {
					t.Errorf("%s outside %dx%d: %+v", name, tc.w, tc.h, r)
				}
			}
			if f.Content.Bottom() > f.Takeaway.Y || f.Takeaway.Bottom() > f.Source.Y {
				t.Fatalf("chrome regions overlap: %+v", f)
			}
			if f.Basis != ChromeBasisSlideFallback {
				t.Errorf("basis = %q, want slide_fallback", f.Basis)
			}
		})
	}
}

func TestResolveChromeFrameReservationMonotonic(t *testing.T) {
	base := ResolveChromeFrame(nil, nil, 12192000, 6858000, false, false)
	source := ResolveChromeFrame(nil, nil, 12192000, 6858000, false, true)
	both := ResolveChromeFrame(nil, nil, 12192000, 6858000, true, true)
	if base.Content.CY <= source.Content.CY || source.Content.CY <= both.Content.CY {
		t.Fatalf("reservations do not reduce content monotonically: %d %d %d", base.Content.CY, source.Content.CY, both.Content.CY)
	}
}

func TestResolveChromeFrameNoFitAndReference(t *testing.T) {
	// A layout whose footer sits just below a tall body leaves no room for
	// the band stack: the frame must report Fits=false instead of overlapping.
	cramped := &types.LayoutMetadata{
		ID: "cramped",
		Placeholders: []types.PlaceholderInfo{
			{Type: types.PlaceholderTitle, Bounds: types.BoundingBox{X: 500000, Y: 200000, Width: 11000000, Height: 3600000}},
			{Type: types.PlaceholderBody, Bounds: types.BoundingBox{X: 500000, Y: 3900000, Width: 11000000, Height: 1500000}},
		},
		FooterRegions: []types.ChromeRegion{{Type: "ftr", X: 500000, Y: 5600000, Width: 4000000, Height: 300000}},
	}
	if f := ResolveChromeFrame(cramped, nil, 12192000, 6858000, true, true); f.Fits {
		t.Errorf("expected Fits=false for cramped layout, got %+v", f)
	}
	if f := ResolveChromeFrame(cramped, nil, 12192000, 6858000, false, false); !f.Fits {
		t.Error("no bands requested must always fit")
	}

	// A title-only layout's bands share its title column, the span its
	// shape_grid content takes, not the reference body column
	// (go-slide-creator-svrpx).
	ref := &types.LayoutMetadata{ID: "ref", Placeholders: []types.PlaceholderInfo{
		{Type: types.PlaceholderBody, Bounds: types.BoundingBox{X: 700000, Y: 1500000, Width: 10000000, Height: 4000000}},
	}}
	titleOnly := &types.LayoutMetadata{ID: "t", Placeholders: []types.PlaceholderInfo{
		{Type: types.PlaceholderTitle, Bounds: types.BoundingBox{X: 300000, Y: 300000, Width: 11000000, Height: 1000000}},
	}}
	f := ResolveChromeFrame(titleOnly, ref, 12192000, 6858000, true, false)
	if f.Basis != ChromeBasisLayoutTitle || f.Takeaway.X != 300000 || f.Takeaway.CX != 12192000-2*300000 {
		t.Errorf("title column not used: %+v", f)
	}
	// Without a title the reference body column still applies.
	noTitle := &types.LayoutMetadata{ID: "b"}
	if nf := ResolveChromeFrame(noTitle, ref, 12192000, 6858000, true, false); nf.Basis != ChromeBasisReferenceLayout || nf.Takeaway.X != 700000 {
		t.Errorf("reference geometry not used: %+v", nf)
	}
	if f.HasFooter {
		t.Error("a known layout without footer regions must not borrow the reference footers")
	}
}

// TestBuildProfileCacheInvalidatesOnTemplateBytes verifies the profile cache is
// keyed by content hash: rewriting the template at the same path with different
// bytes (here a different slide size) yields a fresh profile, not a stale hit.
func TestBuildProfileCacheInvalidatesOnTemplateBytes(t *testing.T) {
	src, err := os.ReadFile(filepath.Join("..", "..", "templates", "midnight-blue.pptx"))
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "tpl.pptx")
	if err := os.WriteFile(path, src, 0o600); err != nil {
		t.Fatal(err)
	}
	first := buildProfileAt(t, path)

	// Same path, new bytes: switch the canvas to 4:3.
	if err := os.WriteFile(path, rewriteZipEntry(t, src, "ppt/presentation.xml", func(s string) string {
		return strings.Replace(s, `<p:sldSz cx="12192000" cy="6858000"/>`, `<p:sldSz cx="9144000" cy="6858000"/>`, 1)
	}), 0o600); err != nil {
		t.Fatal(err)
	}
	second := buildProfileAt(t, path)

	if first.TemplateHash == second.TemplateHash {
		t.Fatal("template hash did not change with template bytes")
	}
	if second.SlideWidth != 9144000 || second.AspectRatio != "4:3" {
		t.Fatalf("stale profile after template change: %dx%d %s", second.SlideWidth, second.SlideHeight, second.AspectRatio)
	}
	if first.Geometry[0].Frame.Canvas.CX == second.Geometry[0].Frame.Canvas.CX {
		t.Error("geometry not rebuilt for the new canvas")
	}
}

func buildProfileAt(t *testing.T, path string) *TemplateProfile {
	t.Helper()
	r, err := OpenTemplate(path)
	if err != nil {
		t.Fatalf("OpenTemplate: %v", err)
	}
	defer func() { _ = r.Close() }()
	p, err := BuildProfile(r)
	if err != nil {
		t.Fatalf("BuildProfile: %v", err)
	}
	return p
}

func rewriteZipEntry(t *testing.T, data []byte, name string, edit func(string) string) []byte {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		content, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil {
			t.Fatal(err)
		}
		if f.Name == name {
			content = []byte(edit(string(content)))
		}
		w, err := zw.Create(f.Name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(content); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func findBody(l *types.LayoutMetadata) *types.PlaceholderInfo {
	for i := range l.Placeholders {
		if t := l.Placeholders[i].Type; t == types.PlaceholderBody || t == types.PlaceholderContent {
			return &l.Placeholders[i]
		}
	}
	return nil
}

func rectsOverlap(a, b ChromeRect) bool {
	return a.X < b.X+b.CX && b.X < a.X+a.CX && a.Y < b.Y+b.CY && b.Y < a.Y+a.CY
}

// TestChromeFrameReservesTheTakeawayItsTextNeeds pins go-slide-creator-me53q:
// the frame used to reserve a 40.5pt (two-line) band under every takeaway, so
// a one-line takeaway left 17pt of empty band and every pattern under it lost
// 17pt of content height. The band is now reserved by the takeaway's measured
// line count at the layout's real band width, on every bundled template.
func TestChromeFrameReservesTheTakeawayItsTextNeeds(t *testing.T) {
	const (
		oneLine = "Margin recovers in the second half"
		twoLine = "Margin recovers in the second half as the pricing reset lands in the three largest regions, the freight contract reprices and the two loss-making plants close on schedule in the autumn"
	)
	matches := testutil.AllPaths()
	if len(matches) == 0 {
		t.Fatal("no templates")
	}
	for _, path := range matches {
		name := strings.TrimSuffix(filepath.Base(path), ".pptx")
		t.Run(name, func(t *testing.T) {
			r, err := OpenTemplate(path)
			if err != nil {
				t.Fatalf("OpenTemplate: %v", err)
			}
			defer func() { _ = r.Close() }()
			p, err := BuildProfile(r)
			if err != nil {
				t.Fatalf("BuildProfile: %v", err)
			}
			ref := p.ReferenceLayout()
			if ref == nil {
				t.Skip("no One Content layout")
			}
			if ref.BodyFont == "" {
				t.Errorf("parsed layout carries no body font; the takeaway would be measured in the Arial fallback")
			}
			none := p.ChromeFrameForTakeaway(ref.ID, "", true)
			one := p.ChromeFrameForTakeaway(ref.ID, oneLine, true)
			two := p.ChromeFrameForTakeaway(ref.ID, twoLine, true)
			if !none.Takeaway.IsZero() {
				t.Errorf("no takeaway reserved a band: %+v", none.Takeaway)
			}
			// Two lines keep the band every takeaway used to get.
			if want := max(p.SlideHeight*750/10000, 300000); two.Takeaway.CY != want {
				t.Errorf("two-line takeaway band = %.1fpt, want %.1fpt", float64(two.Takeaway.CY)/12700, float64(want)/12700)
			}
			if one.Takeaway.CY < TakeawayTextHeightEMU(1) {
				t.Errorf("one-line takeaway band = %.1fpt, under the 23pt its text needs", float64(one.Takeaway.CY)/12700)
			}
			if gain := float64(one.Content.CY-two.Content.CY) / 12700; gain != 17 {
				t.Errorf("a one-line takeaway leaves the content %.1fpt more than a two-line one, want 17pt", gain)
			}
			for label, f := range map[string]ChromeFrame{"one-line": one, "two-line": two} {
				if gap := f.Source.Y - f.Takeaway.Bottom(); gap < 12*12700 {
					t.Errorf("%s: takeaway sits %.1fpt above the source line, want at least 12pt", label, float64(gap)/12700)
				}
				if gap := f.Takeaway.Y - f.Content.Bottom(); gap < 16*12700 {
					t.Errorf("%s: content ends %.1fpt above the takeaway, want at least 16pt", label, float64(gap)/12700)
				}
			}
			// The bare frame and the text frame agree for a one-line takeaway.
			if bare := p.ChromeFrame(ref.ID, true, true); bare != one {
				t.Errorf("ChromeFrame(true) = %+v, ChromeFrameForTakeaway(one line) = %+v", bare, one)
			}
			// A third line never grows the band past two lines: the takeaway
			// fit finding refuses it instead.
			if three := p.ChromeFrameForTakeaway(ref.ID, twoLine+" "+twoLine, true); three.Takeaway != two.Takeaway {
				t.Errorf("three-line takeaway band %+v, want the two-line band %+v", three.Takeaway, two.Takeaway)
			}
		})
	}
}

// TestTakeawayLinesReservesTheSecondLineNearTheEdge: a takeaway within 4% of
// the line end reserves two lines, so a slightly wider renderer font cannot
// wrap it into a band that was reserved for one.
func TestTakeawayLinesReservesTheSecondLineNearTheEdge(t *testing.T) {
	const band = int64(600 * 12700)
	text := "Margin"
	for TakeawayLines(text+" recovers", "Arial", band, 1) == 1 {
		text += " recovers"
	}
	// text is the longest run of words that still fits one line as drawn.
	if got := TakeawayLines(text, "Arial", band, 1); got != 1 {
		t.Fatalf("setup: %q measures %d lines", text, got)
	}
	if got := TakeawayLines(text, "Arial", int64(float64(band)*0.5), takeawayWrapSlack); got < 2 {
		t.Errorf("half-width band: %d lines, want a wrap", got)
	}
	const h = int64(6858000)
	if one, two, five := TakeawayBandHeightEMU(1, h), TakeawayBandHeightEMU(2, h), TakeawayBandHeightEMU(5, h); one != 298450 || two != 514350 || five != two {
		t.Errorf("band heights on a 7.5in slide = %d / %d / %d EMU, want 23.5pt / 40.5pt / 40.5pt", one, two, five)
	}
	if TakeawayTextHeightEMU(1) != 23*12700 || TakeawayTextHeightEMU(2) != 40*12700 {
		t.Errorf("text heights = %d / %d EMU, want 23pt / 40pt", TakeawayTextHeightEMU(1), TakeawayTextHeightEMU(2))
	}
}

// A badge the master draws at the title's right end is a mark the frame
// reports for the generator's title clamp; a full-width band is a backdrop
// and is not (go-slide-creator-7gndv).
func TestResolveChromeFrameReportsSmallTitleArt(t *testing.T) {
	layout := &types.LayoutMetadata{
		Placeholders: []types.PlaceholderInfo{
			{Type: types.PlaceholderTitle, Bounds: types.BoundingBox{X: 731520, Y: 457200, Width: 9692640, Height: 1005840}},
			{Type: types.PlaceholderBody, Bounds: types.BoundingBox{X: 731520, Y: 1737360, Width: 10728960, Height: 4206240}},
		},
		DecorRegions: []types.DecorRegion{
			{Source: "master", Name: "Badge", X: 10058400, Y: 320040, Width: 1737360, Height: 457200},
			{Source: "master", Name: "Top Band", X: 0, Y: 0, Width: 12192000, Height: 411480},
		},
	}
	frame := ResolveChromeFrame(layout, nil, 12192000, 6858000, false, false)
	if frame.TitleArt[0].X != 10058400 || frame.TitleArt[1].CX != 0 {
		t.Fatalf("TitleArt = %+v, want only the badge", frame.TitleArt)
	}
}

// A source band whose left end sits on a corner piece starts after it; a mark
// that would leave a stub, or one clear of the band, changes nothing
// (go-slide-creator-7gndv).
func TestClearBandOfMarks(t *testing.T) {
	band := ChromeRect{X: 640080, Y: 6400000, CX: 10900000, CY: 200000}
	corner := [TitleArtSlots]ChromeRect{{X: 0, Y: 6300000, CX: 1000000, CY: 558000}}
	got := clearBandOfMarks(band, corner, 97536)
	if got.X != 1097536 || got.X+got.CX != band.X+band.CX {
		t.Errorf("band = %+v, want it to start at 1097536 and keep its right edge", got)
	}
	clear := [TitleArtSlots]ChromeRect{{X: 0, Y: 6800000, CX: 1000000, CY: 50000}}
	if got := clearBandOfMarks(band, clear, 97536); got != band {
		t.Errorf("a mark below the band moved it: %+v", got)
	}
	wide := [TitleArtSlots]ChromeRect{{X: 0, Y: 6300000, CX: 9000000, CY: 558000}}
	if got := clearBandOfMarks(band, wide, 97536); got != band {
		t.Errorf("a mark that would leave a stub moved the band: %+v", got)
	}
}
