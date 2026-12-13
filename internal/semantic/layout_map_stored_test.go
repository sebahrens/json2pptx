package semantic

import (
	"os"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/layoutmapstore"
	"github.com/sebahrens/json2pptx/internal/types"
)

// A stored entry is checked the way a meta.layout_map entry is
// (go-slide-creator-bmuwc): unknown layout, unknown box, wrong box type,
// vertical text, a slot twice, and a layout the never list excludes.
func TestCheckLayoutMapEntriesRunsTheMetaLayoutMapChecks(t *testing.T) {
	analysis := mapFixture()
	vertical := types.LayoutMetadata{ID: "slideLayout9", Name: "Vertical", VerticalText: true, Placeholders: []types.PlaceholderInfo{
		sigTitle(), sigPH("body", types.PlaceholderBody, 1, 32, 100, 896, 360, 900)}}
	analysis.Layouts = append(analysis.Layouts, vertical)

	good := LayoutMapEntry{Kind: "photo_grid", Layout: "Trio", Slots: map[string]string{
		"item_1.image": "picA", "item_2.image": "picB", "item_3.image": "picC"}}
	cases := []struct {
		name  string
		entry LayoutMapEntry
		never []string
		want  string
	}{
		{"unknown layout", LayoutMapEntry{Kind: "photo_grid", Layout: "Nope"}, nil, "not a layout of this template"},
		{"unknown box", LayoutMapEntry{Kind: "photo_grid", Layout: "Trio", Slots: map[string]string{"item_1.image": "noBox"}}, nil, "noBox"},
		{"picture slot in a text box", LayoutMapEntry{Kind: "photo_grid", Layout: "Trio", Slots: map[string]string{"item_1.image": "lead"}}, nil, "takes"},
		{"vertical text", LayoutMapEntry{Kind: "photo_grid", Layout: "Vertical", Slots: map[string]string{"item_1.image": "body"}}, nil, "vertical text"},
		{"unknown slot", LayoutMapEntry{Kind: "photo_grid", Layout: "Trio", Slots: map[string]string{"item_1.imag": "picA"}}, nil, "item_1.image"},
		{"never listed", good, []string{"trio"}, "never"},
	}
	for _, c := range cases {
		got := CheckLayoutMapEntries([]LayoutMapEntry{c.entry}, c.never, analysis)
		if len(got) == 0 {
			t.Errorf("%s: no problem reported", c.name)
			continue
		}
		var msgs []string
		for _, p := range got {
			msgs = append(msgs, p.Diagnostic.Message)
			if p.Index != 0 {
				t.Errorf("%s: problem attributed to entry %d", c.name, p.Index)
			}
		}
		if !strings.Contains(strings.Join(msgs, " | "), c.want) {
			t.Errorf("%s: messages %q do not mention %q", c.name, msgs, c.want)
		}
	}
	if got := CheckLayoutMapEntries([]LayoutMapEntry{good}, nil, analysis); len(got) != 0 {
		t.Errorf("a valid entry reported %+v", got)
	}
	twice := CheckLayoutMapEntries([]LayoutMapEntry{good, good}, nil, analysis)
	if len(twice) == 0 || twice[0].Index != 1 {
		t.Errorf("an entry listed twice: %+v, want a problem on entry 1", twice)
	}
}

func TestApplyStoredLayoutMapAddsOnlyKindsTheDeckDoesNotMap(t *testing.T) {
	tpl := t.TempDir() + "/acme.pptx"
	writeStoredTemplate(t, tpl, "template bytes")
	err := layoutmapstore.Write(tpl, &layoutmapstore.File{LayoutMap: []layoutmapstore.Entry{
		{Kind: "photo_grid", Layout: "Trio", Slots: map[string]string{"item_1.image": "picA"}},
		{Kind: "quote", Layout: "Text page"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	result := func(authored ...LayoutMapEntry) *CompileResult {
		spec := &DeckSpec{Meta: DeckMeta{Title: "Deck", LayoutMap: authored},
			Slides: []SlideSpec{{Kind: KindPhotoGrid, Body: photoGridBody()}}}
		_, cr, err := Compile(spec, CompileOptions{Strict: StrictnessOff, DefaultTemplate: "midnight-blue"})
		if err != nil {
			t.Fatal(err)
		}
		return cr
	}

	cr := result()
	ApplyStoredLayoutMap(cr, tpl)
	if len(cr.IR.LayoutMap) != 1 || cr.IR.LayoutMap[0].Layout != "Trio" {
		t.Fatalf("layout map = %+v, want the stored photo_grid entry only (quote is not in the deck)", cr.IR.LayoutMap)
	}
	if n := countRouteInfo(cr, "stored layout map applies to photo_grid"); n != 1 {
		t.Errorf("%d stored-map info findings, want one per deck", n)
	}

	cr = result(LayoutMapEntry{Kind: "photo_grid", Layout: "Text page"})
	ApplyStoredLayoutMap(cr, tpl)
	if len(cr.IR.LayoutMap) != 1 || cr.IR.LayoutMap[0].Layout != "Text page" || countRouteInfo(cr, "stored layout map") != 0 {
		t.Errorf("an authored entry must win silently: %+v", cr.IR.LayoutMap)
	}

	// A template without a sidecar changes nothing.
	other := t.TempDir() + "/other.pptx"
	writeStoredTemplate(t, other, "x")
	cr = result()
	ApplyStoredLayoutMap(cr, other)
	if len(cr.IR.LayoutMap) != 0 || countRouteInfo(cr, "stored layout map") != 0 {
		t.Errorf("no sidecar, yet the map or findings changed: %+v", cr.IR.LayoutMap)
	}
}

func countRouteInfo(cr *CompileResult, sub string) int {
	n := 0
	for _, d := range cr.Diagnostics {
		if d.Severity == "info" && strings.Contains(d.Message, sub) {
			n++
		}
	}
	return n
}

func writeStoredTemplate(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}
