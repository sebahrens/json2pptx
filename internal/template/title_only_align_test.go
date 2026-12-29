package template

import "testing"

// A title-only layout's title, takeaway and source sit on the edges of the
// column its grid content uses, which is the body column of the template's text
// layout (go-slide-creator-xf18a). Beside studio-rail's rail they sat 0.9in
// right of the exhibit.
func TestTitleOnlyFrameSharesBodyEdgesOnShippedTemplates(t *testing.T) {
	for _, name := range []string{"atlas-multimaster", "harbor-artwork", "midnight-blue", "studio-rail", "warm-coral"} {
		t.Run(name, func(t *testing.T) {
			r, err := OpenTemplate("../../templates/" + name + ".pptx")
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = r.Close() }()
			p, err := BuildProfile(r)
			if err != nil {
				t.Fatal(err)
			}
			ref := p.ReferenceLayout()
			if ref == nil {
				t.Fatal("no reference layout")
			}
			// studio-rail's text layout with its title on top, not the rail
			// variant the reference binding may pick.
			for i := range p.Layouts {
				if p.Layouts[i].Name == "Content Top Title" {
					ref = &p.Layouts[i]
				}
			}
			want := p.ChromeFrame(ref.ID, true, true)
			checked := false
			for i := range p.Layouts {
				if p.Layouts[i].Name != "Title Only" {
					continue
				}
				checked = true
				got := p.ChromeFrame(p.Layouts[i].ID, true, true)
				if got.Content.X != want.Content.X || got.Takeaway.X != want.Content.X || got.Source.X != want.Content.X {
					t.Errorf("%s: left edges content %d, takeaway %d, source %d; body layout %d",
						p.Layouts[i].ID, got.Content.X, got.Takeaway.X, got.Source.X, want.Content.X)
				}
			}
			if !checked {
				t.Skip("no Title Only layout")
			}
		})
	}
}
