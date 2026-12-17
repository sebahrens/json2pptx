package slides

import (
	"fmt"
	"strings"

	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/pptx"
)

// CompileTitle compiles a title slide: a title placeholder plus an optional
// subtitle. The deck's opening chrome carries no body content.
func CompileTitle(in Input) (*deckinput.SlideInput, []SourceLink, error) {
	slide := &deckinput.SlideInput{SlideType: "title", LayoutID: in.Layout, OptionalPictureSlots: true}
	var links []SourceLink

	if in.Title != "" {
		idx := appendContent(slide, textContent("title", in.Title))
		links = append(links, SourceLink{
			RawPath:      fmt.Sprintf("%s.content[%d].text_value", in.rawSlide(), idx),
			SemanticPath: in.semSlide() + ".title",
		})
	}

	if eyebrow := strField(in.Body, "eyebrow"); eyebrow != "" {
		slide.Eyebrow = eyebrow
		links = append(links, SourceLink{
			RawPath:      in.rawSlide() + ".eyebrow",
			SemanticPath: in.semSlide() + ".eyebrow",
		})
	}

	if subtitle := strField(in.Body, "subtitle"); subtitle != "" {
		idx := appendContent(slide, textContent("subtitle", subtitle))
		links = append(links, SourceLink{
			RawPath:      fmt.Sprintf("%s.content[%d].text_value", in.rawSlide(), idx),
			SemanticPath: in.semSlide() + ".subtitle",
		})
	}
	links = append(links, appendCoverImage(slide, in)...)

	// The byline joins who the deck is for, who presents it and when; the
	// accent asks the renderer for a theme band when the layout draws no art
	// of its own (go-slide-creator-zbsi4).
	slide.CoverAccent = true
	if byline := coverByline(in.Body); byline != "" {
		slide.Byline = byline
		links = append(links, SourceLink{RawPath: in.rawSlide() + ".byline", SemanticPath: in.semSlide() + ".presenter"})
	}

	return slide, links, nil
}

// coverByline is the title slide's audience, presenter and date joined into one
// line, in that order; empty when none is set.
func coverByline(body map[string]any) string {
	var parts []string
	for _, key := range []string{"audience", "presenter", "date"} {
		if v := strField(body, key); v != "" {
			parts = append(parts, v)
		}
	}
	return strings.Join(parts, " · ")
}

// appendCoverImage fills the layout's picture slot with the payload's optional
// image (title and closing kinds). A layout without a picture slot remaps it
// and says so (placeholder_remapped); a layout with one the slide does not fill
// drops it silently (OptionalPictureSlots).
func appendCoverImage(slide *deckinput.SlideInput, in Input) []SourceLink {
	img := imageCaseImageFrom(in.Body)
	if img == nil {
		return nil
	}
	return appendSlotField(slide, in, KindLayout{}, slotField{Slot: "image", Sem: ".image", Image: img, Text: in.Title})
}

// CompileSection compiles a section-divider slide. Shipped templates reserve
// section divider body placeholders for decorative section numbers, so the
// semantic subtitle is intentionally not emitted as placeholder content: doing
// so would be remapped into the section-number slot by placeholder fallback.
func CompileSection(in Input) (*deckinput.SlideInput, []SourceLink, error) {
	if show, _ := in.Body["show_chapters"].(bool); show && len(in.Chapters) >= 2 {
		body := map[string]any{"current": in.CurrentChapter}
		items := make([]any, len(in.Chapters))
		for i, title := range in.Chapters {
			items[i] = title
		}
		body["sections"] = items
		chapterInput := in
		chapterInput.Body = body
		slide, links, err := CompileAgenda(chapterInput)
		if slide != nil {
			slide.SectionTitle = pptx.StripAccentMarkup(in.Title)
			for i, path := range in.ChapterSourcePaths {
				links = append(links, SourceLink{RawPath: fmt.Sprintf("%s.pattern.values.items[%d]", in.rawSlide(), i), SemanticPath: path + ".title"})
			}
			links = append(links, SourceLink{RawPath: in.rawSlide() + ".pattern.overrides.highlight", SemanticPath: in.semSlide() + ".show_chapters"})
			// The chapter list is the divider's own message: the question goes
			// to the speaker notes rather than into a slide with no slot for it.
			if q := strField(in.Body, "question"); q != "" {
				slide.SpeakerNotes = "This part answers: " + q
			}
		}
		return slide, links, err
	}
	slide := &deckinput.SlideInput{SlideType: "section", LayoutID: in.Layout}
	var links []SourceLink
	// Omit the second line when it repeats the title verbatim.
	if q := strField(in.Body, "question"); q != "" && q != in.Title {
		slide.SectionLine = q
		links = append(links, SourceLink{RawPath: in.rawSlide() + ".section_line", SemanticPath: in.semSlide() + ".question"})
	}
	// appendix: true marks back matter: no chapter number, and the divider
	// does not advance the numbering of later sections (go-slide-creator-deb2h).
	if appendix, _ := in.Body["appendix"].(bool); appendix {
		slide.SectionNumber = &deckinput.SectionNumberInput{Suppress: true}
		// The raw divider keeps the mark so the renderer numbers the back
		// matter A1, A2, … (go-slide-creator-khzni).
		slide.Appendix = true
	}

	if in.Title != "" {
		idx := appendContent(slide, textContent("title", in.Title))
		links = append(links, SourceLink{
			RawPath:      fmt.Sprintf("%s.content[%d].text_value", in.rawSlide(), idx),
			SemanticPath: in.semSlide() + ".title",
		})
	}

	return slide, links, nil
}

// CompileClosing compiles a closing slide. With bullets/points it renders as a
// content slide (title + bullets); otherwise it renders a title and optional
// subtitle on the layout the planner chose — the template's own "closing"
// layout, not the cover, which made the closer a second title slide
// (go-slide-creator-maq6l). "closing" is a template layout name, not a
// slide_type hint, so the slide_type stays title/content.
func CompileClosing(in Input) (*deckinput.SlideInput, []SourceLink, error) {
	var links []SourceLink

	bullets, sourceField := closingBullets(in.Body)
	if len(bullets) > 0 {
		slide := &deckinput.SlideInput{SlideType: "content"}
		if in.Title != "" {
			idx := appendContent(slide, textContent("title", in.Title))
			links = append(links, SourceLink{
				RawPath:      fmt.Sprintf("%s.content[%d].text_value", in.rawSlide(), idx),
				SemanticPath: in.semSlide() + ".title",
			})
		}
		if subtitle := strField(in.Body, "subtitle"); subtitle != "" {
			// The subtitle leads the asks as the paragraph above them: it was
			// dropped here before (go-slide-creator-rb3e5).
			idx := appendContent(slide, bodyAndBulletsContent("body", subtitle, bullets))
			raw := fmt.Sprintf("%s.content[%d].body_and_bullets_value", in.rawSlide(), idx)
			links = append(links,
				SourceLink{RawPath: raw, SemanticPath: in.semSlide() + "." + sourceField},
				SourceLink{RawPath: raw, SemanticPath: in.semSlide() + ".subtitle"})
			return slide, links, nil
		}
		idx := appendContent(slide, bulletsContent("body", bullets))
		links = append(links, SourceLink{
			RawPath:      fmt.Sprintf("%s.content[%d].bullets_value", in.rawSlide(), idx),
			SemanticPath: in.semSlide() + "." + sourceField,
		})
		return slide, links, nil
	}

	slide := &deckinput.SlideInput{SlideType: "title", LayoutID: in.Layout, OptionalPictureSlots: true}
	if in.Title != "" {
		idx := appendContent(slide, textContent("title", in.Title))
		links = append(links, SourceLink{
			RawPath:      fmt.Sprintf("%s.content[%d].text_value", in.rawSlide(), idx),
			SemanticPath: in.semSlide() + ".title",
		})
	}
	if subtitle := strField(in.Body, "subtitle"); subtitle != "" {
		idx := appendContent(slide, textContent("subtitle", subtitle))
		links = append(links, SourceLink{
			RawPath:      fmt.Sprintf("%s.content[%d].text_value", in.rawSlide(), idx),
			SemanticPath: in.semSlide() + ".subtitle",
		})
	}
	links = append(links, appendCoverImage(slide, in)...)
	// A closing is the ask and where to take it: the contact and the next date
	// join into the byline, and the accent asks the renderer for a theme band
	// when the layout draws no art of its own, so the last slide is designed
	// like the first and not a bare title (go-slide-creator-7aa56).
	slide.CoverAccent = true
	var byline []string
	for _, key := range []string{"contact", "date"} {
		if v := strField(in.Body, key); v != "" {
			byline = append(byline, v)
		}
	}
	if len(byline) > 0 {
		slide.Byline = strings.Join(byline, " · ")
		links = append(links, SourceLink{RawPath: in.rawSlide() + ".byline", SemanticPath: in.semSlide() + ".contact"})
	}
	return slide, links, nil
}

// ClosingHasBullets reports whether a closing payload renders as a content
// slide (title + bullets) rather than on the template's closing layout.
func ClosingHasBullets(body map[string]any) bool {
	b, _ := closingBullets(body)
	return len(b) > 0
}

// closingBullets returns the closing slide's bullet list and the semantic field
// it came from, preferring "bullets" then "points".
func closingBullets(body map[string]any) ([]string, string) {
	if b, ok := stringList(body, "bullets"); ok && len(b) > 0 {
		return b, "bullets"
	}
	if b, ok := stringList(body, "points"); ok && len(b) > 0 {
		return b, "points"
	}
	return nil, ""
}

// CompileClosingAsksDrawn compiles a closing slide's bullets as the numbered
// rows of the next-steps pattern: the drawn form a native list gives way to
// where the template body would leave the page empty
// (go-slide-creator-rb3e5). The subtitle, which the pattern has no line for,
// becomes the takeaway band when the slide has none; ok is false when it
// would be dropped, and the native list stays.
func CompileClosingAsksDrawn(in Input) (*deckinput.SlideInput, []SourceLink, bool) {
	bullets, field := closingBullets(in.Body)
	if len(bullets) == 0 {
		return nil, nil, false
	}
	subtitle := strField(in.Body, "subtitle")
	if subtitle != "" && firstNonEmpty(in.Takeaway, strField(in.Body, "takeaway")) != "" {
		return nil, nil, false
	}
	actions := make([]any, len(bullets))
	for i, b := range bullets {
		actions[i] = b
	}
	cin := in
	cin.Body = map[string]any{"actions": actions}
	if subtitle != "" {
		cin.Takeaway = subtitle
	}
	slide, links, err := CompileNextSteps(cin)
	if err != nil || slide == nil || slide.Pattern == nil {
		return nil, nil, false
	}
	for i := range links {
		switch {
		case strings.HasSuffix(links[i].SemanticPath, ".actions"):
			links[i].SemanticPath = in.semSlide() + "." + field
		case strings.HasSuffix(links[i].SemanticPath, ".takeaway"):
			links[i].SemanticPath = in.semSlide() + ".subtitle"
		}
	}
	return slide, links, true
}
