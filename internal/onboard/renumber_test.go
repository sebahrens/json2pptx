package onboard

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/testutil/bigtemplate"
)

// Renumbering the layouts of a 66-layout template (duplicate display names are
// keyed by their slideLayoutN id, families of identical layouts pick their
// base by layout number) must leave a draft that still embeds and validates:
// no dangling or cyclic variant_of, no family without a base.
func TestRenumberedLargeTemplateDraftStillValidates(t *testing.T) {
	for _, reviewed := range []bool{false, true} {
		dir := t.TempDir()
		opts := bigtemplate.DefaultOptions()
		opts.Hints = false
		write := func(o bigtemplate.Options) string {
			p := filepath.Join(dir, "big.pptx")
			if err := os.WriteFile(p, bigtemplate.MustBuild(t, o).Bytes, 0o644); err != nil {
				t.Fatal(err)
			}
			return p
		}
		path := write(opts)
		first, _ := draftFile(t, path, nil)
		if reviewed {
			// Review the first layout of every family and one keyed by id.
			for _, e := range first.Entries {
				if h := first.LayoutHints[e.Key]; h.Family != "" && h.VariantOf == "" {
					h.Reviewed = true
					first.LayoutHints[e.Key] = h
				}
			}
		}
		renum := opts
		renum.ShuffleNumbers, renum.ShuffleZip = false, false
		path = write(renum)
		second, _ := draftFile(t, path, first)
		if !second.Drift.Empty() {
			t.Errorf("reviewed=%v: renumbering reported drift %+v", reviewed, second.Drift)
		}
		if err := EmbedHints(path, path, second.LayoutHints); err != nil {
			t.Fatal(err)
		}
		r, err := template.OpenTemplate(path)
		if err != nil {
			t.Fatal(err)
		}
		v := template.ValidateTemplateMetadata(r, false)
		_ = r.Close()
		if !v.Valid {
			t.Errorf("reviewed=%v: draft after renumbering fails validation: %v", reviewed, v.AllIssues())
		}
	}
}
