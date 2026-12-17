package main

import (
	"archive/zip"
	"context"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/sebahrens/json2pptx/internal/pptx"
)

// revertWrappedMoves puts the bad slides back on the pages they were on and
// renders again. A slide whose figure wraps on that page too gains nothing from
// going back, so it returns to the page it was moved to and the deck renders a
// last time. The render returned is the last one made.
func revertWrappedMoves(ctx context.Context, input *PresentationInput, opts RenderOptions, font string, moved map[int]string, bad []int,
	cleanup func()) (RenderResult, func(), error) {
	target := map[int]string{}
	for _, i := range bad {
		target[i] = input.Slides[i].LayoutID
		input.Slides[i].LayoutID = moved[i]
	}
	cleanup()
	runRes, cleanup, err := RunPresentation(ctx, input, opts)
	if err != nil {
		return runRes, cleanup, err
	}
	stillWrapped := movedSlidesWithWrappedFigures(runRes.OutputPath, font, target, len(input.Slides))
	if len(stillWrapped) == 0 {
		return runRes, cleanup, nil
	}
	for _, i := range stillWrapped {
		input.Slides[i].LayoutID = target[i]
	}
	cleanup()
	return RunPresentation(ctx, input, opts)
}

var slideEntryRE = regexp.MustCompile(`^ppt/slides/slide(\d+)\.xml$`)

// movedSlidesWithWrappedFigures are the 0-based indices of the slides the
// default binder moved whose rendered page sets a short figure ("9.5 h") on
// more than one line: a move must never make a figure wrap, so each goes back
// to the page it was on. Nothing is reported when the deck holds more slides
// than the spec (a table or pattern continued on a slide of its own), because
// the slide order no longer names the spec's slides.
func movedSlidesWithWrappedFigures(pptxPath, fontName string, moved map[int]string, specSlides int) []int {
	if len(moved) == 0 || pptxPath == "" {
		return nil
	}
	zr, err := zip.OpenReader(pptxPath)
	if err != nil {
		return nil
	}
	defer func() { _ = zr.Close() }()
	type entry struct {
		n int
		f *zip.File
	}
	var slides []entry
	for _, f := range zr.File {
		if m := slideEntryRE.FindStringSubmatch(f.Name); m != nil {
			n, _ := strconv.Atoi(m[1])
			slides = append(slides, entry{n, f})
		}
	}
	slices.SortFunc(slides, func(a, b entry) int { return a.n - b.n })
	// A slide the page cut in two ("(cont.)" on the next slide) is one spec
	// slide: the slides are numbered by the spec slide they came from, and a
	// moved slide that split went back to the page where it held whole.
	spec := make([]int, len(slides))
	data := make([]string, len(slides))
	next, split := -1, map[int]bool{}
	for k, e := range slides {
		rc, err := e.f.Open()
		if err != nil {
			return nil
		}
		b, _ := io.ReadAll(rc)
		_ = rc.Close()
		data[k] = string(b)
		if k > 0 && slideXMLIsContinuation(data[k]) {
			split[next] = true
		} else {
			next++
		}
		spec[k] = next
	}
	if next+1 != specSlides {
		return nil
	}
	var out []int
	for k := range slides {
		i := spec[k]
		if _, ok := moved[i]; !ok || slices.Contains(out, i) {
			continue
		}
		if split[i] || (!slideXMLIsContinuation(data[k]) && len(pptx.WrappedFigures(data[k], fontName)) > 0) {
			out = append(out, i)
		}
	}
	return out
}

var (
	titleShapeRE  = regexp.MustCompile(`(?s)<p:sp>.*?</p:sp>`)
	textRunRE     = regexp.MustCompile(`<a:t>([^<]*)</a:t>`)
	titlePlaceRE  = regexp.MustCompile(`<p:ph[^>]*type="title"`)
	continuedSufx = "(cont.)"
)

// slideXMLIsContinuation reports a slide whose title ends in "(cont.)": the second
// half of a table or pattern the page could not hold on one slide.
func slideXMLIsContinuation(slideXML string) bool {
	for _, sp := range titleShapeRE.FindAllString(slideXML, -1) {
		if !titlePlaceRE.MatchString(sp) {
			continue
		}
		var title string
		for _, m := range textRunRE.FindAllStringSubmatch(sp, -1) {
			title += m[1]
		}
		return strings.HasSuffix(strings.TrimSpace(title), continuedSufx)
	}
	return false
}
