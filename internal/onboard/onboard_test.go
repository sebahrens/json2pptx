package onboard

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/layout"
	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/testutil"
	"github.com/sebahrens/json2pptx/internal/types"
)

func ph(id string, ty types.PlaceholderType, idx int, x, y, w, h int64) types.PlaceholderInfo {
	return types.PlaceholderInfo{ID: id, Type: ty, Index: idx, MaxChars: 300, Bounds: types.BoundingBox{X: x, Y: y, Width: w, Height: h}}
}

// synth builds an analysed layout list with families, a dark variant, photo
// variants and an unclassifiable layout.
func synth() []types.LayoutMetadata {
	T, B, P := types.PlaceholderTitle, types.PlaceholderBody, types.PlaceholderImage
	title := ph("title", T, 0, 500000, 300000, 11000000, 900000)
	body := func(n int) []types.PlaceholderInfo {
		out := []types.PlaceholderInfo{title}
		for i := 0; i < n; i++ {
			out = append(out, ph(fmt.Sprintf("body_%d", i+1), B, 10+i, 500000+int64(i)*3700000, 1500000, 3500000, 4500000))
		}
		return out
	}
	photo := append(body(1), ph("picture", P, 20, 6000000, 1500000, 5000000, 4500000))
	return []types.LayoutMetadata{
		{ID: "slideLayout1", Name: "Title Slide", Placeholders: []types.PlaceholderInfo{title}},
		{ID: "slideLayout2", Name: "Content", Placeholders: body(1)},
		{ID: "slideLayout3", Name: "Content Dark", Placeholders: body(1), BackgroundHex: "#101820"},
		{ID: "slideLayout4", Name: "Content Photo", Placeholders: photo, Tags: []string{"image-right"}},
		{ID: "slideLayout5", Name: "Content Photo 2", Placeholders: photo, Tags: []string{"image-right"}},
		{ID: "slideLayout6", Name: "Three Columns", Placeholders: body(3), Tags: []string{"columns-3"}},
		{ID: "slideLayout7", Name: "Custom Layout 7", Placeholders: []types.PlaceholderInfo{ph("Rectangle 4", types.PlaceholderOther, 5, 0, 0, 100, 100)}},
	}
}

func build(t *testing.T, in Input) *Draft {
	t.Helper()
	if in.Layouts == nil {
		in.Layouts = synth()
	}
	return Build(in)
}

func TestBuildCoversEveryLayoutAndValidatesShape(t *testing.T) {
	d := build(t, Input{Template: "t.pptx"})
	if len(d.Entries) != 7 || len(d.LayoutHints) != 7 {
		t.Fatalf("entries=%d hints=%d, want 7", len(d.Entries), len(d.LayoutHints))
	}
	for _, e := range d.Entries {
		h, ok := d.LayoutHints[e.Key]
		if !ok {
			t.Fatalf("entry %s has no hint under key %q", e.LayoutID, e.Key)
		}
		if h.IntendedUse == "" {
			t.Errorf("%s: no intended_use", e.LayoutID)
		}
		if e.Confidence < 0 || e.Confidence > 1 {
			t.Errorf("%s: confidence %v", e.LayoutID, e.Confidence)
		}
	}
	if got := d.LayoutHints["Content"].Aliases; len(got) != 0 {
		t.Errorf("Content alias = %v, want none (canonical id)", got)
	}
	if h := d.LayoutHints["Three Columns"]; len(h.Aliases) != 1 || h.Aliases[0] != "three-columns" || h.Kind != "columns" {
		t.Errorf("Three Columns hint = %+v", h)
	}
}

func TestBuildFamiliesVariantsAndSelection(t *testing.T) {
	d := build(t, Input{})
	byName := d.LayoutHints
	dark := byName["Content Dark"]
	if dark.Family != "content" || dark.VariantOf == "" || dark.Selection != types.LayoutSelectionExplicitOnly {
		t.Errorf("dark variant = %+v", dark)
	}
	if dark.Variant == nil || dark.Variant.Tone != "dark" {
		t.Errorf("dark variant tone = %+v", dark.Variant)
	}
	if base := byName["Content"]; base.VariantOf != "" || base.Family != "content" || base.Selection != "" {
		t.Errorf("base = %+v", base)
	}
	photo2 := byName["Content Photo 2"]
	if photo2.VariantOf != "Content Photo" || photo2.Variant == nil || photo2.Variant.Count != 2 || photo2.Variant.Image != "right" {
		t.Errorf("photo 2 = %+v variant=%+v", photo2, photo2.Variant)
	}
	if byName["Three Columns"].Family != "" {
		t.Errorf("a layout with a unique stem must not get a family: %+v", byName["Three Columns"])
	}
}

func TestBuildListsUnclassifiedAndLowConfidence(t *testing.T) {
	d := build(t, Input{})
	if len(d.Unclassified) != 1 || d.Unclassified[0].LayoutID != "slideLayout7" {
		t.Fatalf("unclassified = %+v", d.Unclassified)
	}
	if !strings.Contains(d.Unclassified[0].Reason, "not classified") {
		t.Errorf("reason = %q", d.Unclassified[0].Reason)
	}
}

func TestBuildSlotLabelsFromAuthoredNames(t *testing.T) {
	ls := synth()[:2]
	d := Build(Input{Layouts: ls, AuthoredNames: map[string][]string{
		"slideLayout2": {"Title 1", "Key Takeaway"},
	}})
	slots := d.LayoutHints["Content"].Slots
	if s, ok := slots["key_takeaway"]; !ok || s.Idx != 10 {
		t.Errorf("slots = %+v, want key_takeaway idx 10", slots)
	}
	if s, ok := slots["title"]; !ok || s.Idx != 0 {
		t.Errorf("generic authored name must fall back to the placeholder id: %+v", slots)
	}
}

func TestBuildKeepsReviewedEntriesAndReportsNoDriftOnReorder(t *testing.T) {
	first := build(t, Input{})
	// A person reviews one entry and edits it.
	key := "Content Dark"
	h := first.LayoutHints[key]
	h.Reviewed = true
	h.IntendedUse = "Hand written"
	first.LayoutHints[key] = h

	// Reorder and renumber: reverse the layouts and swap two ids.
	ls := synth()
	for i, j := 0, len(ls)-1; i < j; i, j = i+1, j-1 {
		ls[i], ls[j] = ls[j], ls[i]
	}
	for i := range ls {
		switch ls[i].ID {
		case "slideLayout2":
			ls[i].ID = "slideLayout3"
		case "slideLayout3":
			ls[i].ID = "slideLayout2"
		}
	}
	second := Build(Input{Layouts: ls, Previous: first})
	if !second.Drift.Empty() {
		t.Errorf("reorder reported drift: %+v", second.Drift)
	}
	got := second.LayoutHints[key]
	if !got.Reviewed || got.IntendedUse != "Hand written" {
		t.Errorf("reviewed entry changed: %+v", got)
	}
	for _, e := range second.Entries {
		if e.Name == key && e.Status != StatusKept {
			t.Errorf("status = %s, want kept-reviewed", e.Status)
		}
	}
}

func TestBuildReportsAddedRemovedChanged(t *testing.T) {
	first := build(t, Input{})
	ls := synth()
	ls = append(ls[:3], ls[4:]...)                                                                                  // remove Content Photo
	ls[1].Placeholders = append(ls[1].Placeholders, ph("extra", types.PlaceholderBody, 30, 0, 0, 1000000, 1000000)) // change Content
	ls = append(ls, types.LayoutMetadata{ID: "slideLayout9", Name: "Brand New", Placeholders: ls[1].Placeholders[:1]})
	d := Build(Input{Layouts: ls, Previous: first})
	if len(d.Drift.Added) != 1 || !strings.Contains(d.Drift.Added[0], "Brand New") {
		t.Errorf("added = %v", d.Drift.Added)
	}
	if len(d.Drift.Removed) != 1 || !strings.Contains(d.Drift.Removed[0], "Content Photo") {
		t.Errorf("removed = %v", d.Drift.Removed)
	}
	if len(d.Drift.Changed) != 1 || !strings.Contains(d.Drift.Changed[0], "Content (") {
		t.Errorf("changed = %v", d.Drift.Changed)
	}
}

func TestBuildMergesUnreviewedExistingFields(t *testing.T) {
	md := &types.TemplateMetadata{LayoutHints: map[string]types.LayoutHint{
		"slideLayout2": {Deprecated: true, MaxBullets: 4},
	}}
	d := Build(Input{Layouts: synth(), Embedded: md})
	h, ok := d.LayoutHints["slideLayout2"]
	if !ok || !h.Deprecated || h.MaxBullets != 4 || h.IntendedUse == "" {
		t.Errorf("merged hint = %+v (key present: %v)", h, ok)
	}
	if _, dup := d.LayoutHints["Content"]; dup {
		t.Errorf("layout got two keys")
	}
}

func TestCheck(t *testing.T) {
	ls := synth()
	d := Build(Input{Layouts: ls})
	md := &types.TemplateMetadata{LayoutHints: d.LayoutHints}
	if r := Check(ls, md); !r.OK() {
		t.Fatalf("complete catalog failed check: %+v", r)
	}
	ls = append(ls, types.LayoutMetadata{ID: "slideLayout8", Name: "Added Later"})
	r := Check(ls, md)
	if r.OK() || len(r.Undescribed) != 1 {
		t.Errorf("check = %+v, want one undescribed layout", r)
	}
	if r := Check(ls[:2], md); len(r.StaleKeys) == 0 {
		t.Errorf("stale keys not reported: %+v", r)
	}
}

func TestSheetLabelsEverySlot(t *testing.T) {
	ls := synth()
	d := Build(Input{Layouts: ls})
	s := Sheet{Draft: d, Layouts: ls, Previews: map[string]string{"slideLayout2": "previews/slideLayout2.png"},
		PreviewFailed: map[string]string{"slideLayout4": "boom <x>"}, Note: "no renderer"}
	page := s.HTML()
	for _, want := range []string{"Family: content", "Unclassified (needs a person)", "idx 10", "idx 20", "previews/slideLayout2.png", "preview failed: boom &lt;x&gt;", "no renderer"} {
		if !strings.Contains(page, want) {
			t.Errorf("html lacks %q", want)
		}
	}
	svg := s.LayoutSVG("slideLayout4")
	if n := strings.Count(svg, "<text"); n != 3 {
		t.Errorf("slideLayout4 labels = %d, want 3 (title, body, picture)", n)
	}
	md := s.Markdown()
	if !strings.Contains(md, "## Family: content") || !strings.Contains(md, "| Content Dark |") {
		t.Errorf("markdown = %s", md)
	}
}

// ---- real templates -----------------------------------------------------------

func openLayouts(t *testing.T, path string) (*template.Reader, []types.LayoutMetadata, map[string][]string) {
	t.Helper()
	r, err := template.OpenTemplate(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Close() })
	ls, err := template.ParseLayouts(r)
	if err != nil {
		t.Fatal(err)
	}
	authored := map[string][]string{}
	for _, l := range ls {
		for _, p := range l.Placeholders {
			authored[l.ID] = append(authored[l.ID], p.ID)
		}
	}
	if _, err := template.NormalizeLayoutFiles(r, ls); err != nil {
		t.Fatal(err)
	}
	return r, ls, authored
}

// studio-rail is not in the list: its 37 layouts include a "Night" variant of
// each base layout, which the draft marks explicit-only (so the "every layout
// stays auto-selectable" and "selection is unchanged" checks below do not hold
// for it, and the title-only role gains a layout).
func TestShippedTemplatesDraftValidatesAndKeepsSelection(t *testing.T) {
	for _, name := range []string{"midnight-blue", "warm-coral", "atlas-multimaster", "harbor-artwork"} {
		t.Run(name, func(t *testing.T) {
			src := filepath.Join(testutil.TemplatesDir(), name+".pptx")
			_, ls, authored := openLayouts(t, src)
			d := Build(Input{Template: name + ".pptx", Layouts: ls, AuthoredNames: authored})
			if len(d.Entries) != len(ls) {
				t.Fatalf("entries %d != layouts %d", len(d.Entries), len(ls))
			}

			// Selection must be identical with and without the draft applied.
			before := resolveAll(ls)
			applied := cloneLayouts(ls)
			template.ApplyMetadataHints(applied, &types.TemplateMetadata{LayoutHints: d.LayoutHints})
			for _, l := range applied {
				if !l.AutoSelectable() {
					t.Errorf("draft made %s (%s) unselectable: %+v", l.ID, l.Name, l.Hint)
				}
			}
			if after := resolveAll(applied); fmt.Sprint(before) != fmt.Sprint(after) {
				t.Errorf("selection changed:\nbefore %v\nafter  %v", before, after)
			}

			// Embed into a copy and validate with the engine's own checks.
			dst := filepath.Join(t.TempDir(), name+".pptx")
			if err := EmbedHints(src, dst, d.LayoutHints); err != nil {
				t.Fatal(err)
			}
			rr, err := template.OpenTemplate(dst)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = rr.Close() }()
			res := template.ValidateTemplateMetadata(rr, true)
			if !res.Valid {
				t.Fatalf("applied draft invalid: %v", res.AllIssues())
			}
			md := res.Metadata
			if md == nil || len(md.LayoutHints) != len(ls) || md.Name == "" {
				t.Fatalf("metadata after apply: hints=%d name=%q", len(md.LayoutHints), md.Name)
			}
			if r := Check(ls, md); !r.OK() {
				t.Errorf("check after apply: %+v", r)
			}
		})
	}
}

func cloneLayouts(ls []types.LayoutMetadata) []types.LayoutMetadata {
	out := make([]types.LayoutMetadata, len(ls))
	copy(out, ls)
	for i := range out {
		out[i].Tags = append([]string(nil), ls[i].Tags...)
	}
	return out
}

func resolveAll(ls []types.LayoutMetadata) map[string]string {
	out := map[string]string{}
	for _, c := range []string{"title-slide", "content", "two-column", "section-divider", "blank", "agenda", "quote", "image-left", "image-right", "closing", "title-only"} {
		id, ok := layout.ResolveCanonicalLayoutID(c, ls)
		out[c] = fmt.Sprintf("%s/%v", id, ok)
	}
	return out
}

// ---- large synthetic template, end to end -----------------------------------

var cSldName = regexp.MustCompile(`(<p:cSld name=")[^"]*(")`)

// largeTemplate clones a shipped template's layouts into a 60-layout file with
// family-shaped names, written to a temp dir.
func largeTemplate(t *testing.T, order []int) (path string, names []string) {
	t.Helper()
	src := filepath.Join(testutil.TemplatesDir(), "midnight-blue.pptx")
	zr, err := zip.OpenReader(src)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = zr.Close() }()
	files := map[string][]byte{}
	var all []*zip.File
	for _, f := range zr.File {
		rc, _ := f.Open()
		b, _ := io.ReadAll(rc)
		_ = rc.Close()
		files[f.Name] = b
		all = append(all, f)
	}
	bases := []string{"slideLayout4", "slideLayout5", "slideLayout6", "slideLayout7"}
	stems := []string{"Content", "Two Column", "Image Content", "Statement", "Metrics", "Timeline", "Team", "Agenda Style", "Quote Style", "Process"}
	suffix := []string{"", " Dark", " Light 2", " 3", " Alt"}
	var layoutNames []string
	for _, s := range stems {
		for _, sf := range suffix {
			layoutNames = append(layoutNames, s+sf)
		}
	}
	out := map[string][]byte{}
	for name, b := range files {
		if !strings.HasPrefix(name, "ppt/slideLayouts/") {
			out[name] = b
		}
	}
	for i, n := range layoutNames {
		src := bases[i%len(bases)]
		id := 100 + i
		if order != nil {
			id = 100 + order[i%len(order)] + (i/len(order))*len(order)
		}
		x := cSldName.ReplaceAll(files["ppt/slideLayouts/"+src+".xml"], []byte("${1}"+n+"${2}"))
		out[fmt.Sprintf("ppt/slideLayouts/slideLayout%d.xml", id)] = x
		out[fmt.Sprintf("ppt/slideLayouts/_rels/slideLayout%d.xml.rels", id)] = files["ppt/slideLayouts/_rels/"+src+".xml.rels"]
		names = append(names, n)
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, f := range all {
		if b, ok := out[f.Name]; ok {
			w, _ := zw.Create(f.Name)
			_, _ = w.Write(b)
			delete(out, f.Name)
		}
	}
	for n, b := range out {
		w, _ := zw.Create(n)
		_, _ = w.Write(b)
	}
	_ = zw.Close()
	path = filepath.Join(t.TempDir(), "large.pptx")
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	return path, names
}

func draftFile(t *testing.T, path string, prev *Draft) (*Draft, []types.LayoutMetadata) {
	t.Helper()
	r, ls, authored := openLayouts(t, path)
	md, _ := template.ParseMetadata(r)
	return Build(Input{Template: filepath.Base(path), Layouts: ls, AuthoredNames: authored, Embedded: md, Previous: prev}), ls
}

func TestLargeTemplateEndToEnd(t *testing.T) {
	path, names := largeTemplate(t, nil)
	d, ls := draftFile(t, path, nil)
	if len(ls) != len(names) || len(d.Entries) != len(names) {
		t.Fatalf("layouts=%d entries=%d want %d", len(ls), len(d.Entries), len(names))
	}
	if len(d.Families) == 0 {
		t.Fatal("no families drafted")
	}

	// Apply, then validate the template with the engine.
	if err := EmbedHints(path, path, d.LayoutHints); err != nil {
		t.Fatal(err)
	}
	r, err := template.OpenTemplate(path)
	if err != nil {
		t.Fatal(err)
	}
	res := template.ValidateTemplateMetadata(r, true)
	_ = r.Close()
	if !res.Valid {
		t.Fatalf("validate after apply: %v", res.AllIssues())
	}

	// A re-run is stable: no drift, same hints, nothing lost.
	again, _ := draftFile(t, path, d)
	if !again.Drift.Empty() {
		t.Errorf("re-run drift: %+v", again.Drift)
	}
	if len(again.LayoutHints) != len(d.LayoutHints) {
		t.Errorf("hints %d -> %d", len(d.LayoutHints), len(again.LayoutHints))
	}

	// Mark one entry reviewed in the sidecar, then reorder the archive.
	var pick string
	for k := range d.LayoutHints {
		pick = k
		break
	}
	h := d.LayoutHints[pick]
	h.Reviewed, h.IntendedUse = true, "kept by hand"
	d.LayoutHints[pick] = h

	order := make([]int, len(names))
	for i := range order {
		order[i] = len(names) - 1 - i
	}
	reordered, _ := largeTemplate(t, order)
	got, _ := draftFile(t, reordered, d)
	if !got.Drift.Empty() {
		t.Errorf("reordered template reported drift: %+v", got.Drift)
	}
	if kept := got.LayoutHints[pick]; !kept.Reviewed || kept.IntendedUse != "kept by hand" {
		t.Errorf("reviewed entry %q lost after reorder: %+v", pick, kept)
	}

	// --check: a complete catalog passes; a new layout fails.
	_, ls2 := draftFile(t, path, nil)
	r2, _ := template.OpenTemplate(path)
	md, _ := template.ParseMetadata(r2)
	_ = r2.Close()
	if c := Check(ls2, md); !c.OK() {
		t.Errorf("complete catalog failed: %+v", c)
	}
	ls2 = append(ls2, types.LayoutMetadata{ID: "slideLayout999", Name: "Brand New Layout"})
	if c := Check(ls2, md); c.OK() || len(c.Undescribed) != 1 {
		t.Errorf("new layout not caught: %+v", c)
	}
}
