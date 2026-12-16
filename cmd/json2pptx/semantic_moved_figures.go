package main

import (
	"archive/zip"
	"context"
	"io"
	"regexp"
	"slices"
	"strconv"

	"github.com/sebahrens/json2pptx/internal/pptx"
)

// revertWrappedMoves puts the bad slides back on the pages they were on and
// renders again. A slide whose figure wraps on that page too gains nothing from
// going back, so it returns to the page it was moved to and the deck renders a
// last time. The render returned is the last one made.
func revertWrappedMoves(ctx context.Context, input *PresentationInput, opts RenderOptions, font string, moved map[int]string, bad []int,
	runRes RenderResult, cleanup func()) (RenderResult, func(), error) {
	target := map[int]string{}
	for _, i := range bad {
		target[i] = input.Slides[i].LayoutID
		input.Slides[i].LayoutID = moved[i]
	}
	cleanup()
	var err error
	runRes, cleanup, err = RunPresentation(ctx, input, opts)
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
	if len(slides) != specSlides {
		return nil
	}
	slices.SortFunc(slides, func(a, b entry) int { return a.n - b.n })
	var out []int
	for i, e := range slides {
		if _, ok := moved[i]; !ok {
			continue
		}
		rc, err := e.f.Open()
		if err != nil {
			continue
		}
		data, _ := io.ReadAll(rc)
		_ = rc.Close()
		if len(pptx.WrappedFigures(string(data), fontName)) > 0 {
			out = append(out, i)
		}
	}
	return out
}
