package slides

import (
	"encoding/json"
	"fmt"

	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/jsonschema"
)

// Photo-grid slides (go-slide-creator-e7e9k).
//
// Two to four pictures, each with a heading and a short line beneath it. A
// template that binds a layout holding exactly that many items to the kind
// (slots item_N.image, item_N.heading, item_N.body) renders on it; otherwise
// the compiler draws a shape grid: a row of pictures over a row of captions.

const (
	// PhotoGridMin / PhotoGridMax bound the items a grid draws.
	PhotoGridMin = 2
	PhotoGridMax = 4
	// photoGridHeadingMax / photoGridBodyMax are one column's text budgets.
	photoGridHeadingMax = 60
	photoGridBodyMax    = 160
)

// photoGridItem is one picture with its words.
type photoGridItem struct {
	Image   *imageCaseImage
	Heading string
	Body    string
}

func photoGridItems(body map[string]any) []photoGridItem {
	raw, ok := firstList(body, "items")
	if !ok {
		return nil
	}
	var out []photoGridItem
	for _, e := range raw {
		m, isObject := e.(map[string]any)
		if !isObject {
			continue
		}
		out = append(out, photoGridItem{
			Image:   imageCaseImageFrom(m),
			Heading: strField(m, "heading"),
			Body:    strField(m, "body"),
		})
	}
	return out
}

// PhotoGridMissingImages lists the items (by index) with no picture.
func PhotoGridMissingImages(body map[string]any) []int {
	var out []int
	for i, it := range photoGridItems(body) {
		if it.Image == nil {
			out = append(out, i)
		}
	}
	return out
}

// PhotoGridOverBudget explains why the items cannot take the grid, or "" when
// they fit. field is the payload field to edit.
func PhotoGridOverBudget(body map[string]any) (field, why string) {
	items := photoGridItems(body)
	if n := len(items); n < PhotoGridMin || n > PhotoGridMax {
		return "items", fmt.Sprintf("has %d items; a photo grid draws %d–%d", n, PhotoGridMin, PhotoGridMax)
	}
	for i, it := range items {
		switch {
		case it.Heading == "":
			return fmt.Sprintf("items[%d].heading", i), fmt.Sprintf("item %d has no heading", i+1)
		case runeLen(it.Heading) > photoGridHeadingMax:
			return fmt.Sprintf("items[%d].heading", i), fmt.Sprintf("item %d's heading is %d characters; a column holds %d", i+1, runeLen(it.Heading), photoGridHeadingMax)
		case runeLen(it.Body) > photoGridBodyMax:
			return fmt.Sprintf("items[%d].body", i), fmt.Sprintf("item %d's body is %d characters; a column holds %d", i+1, runeLen(it.Body), photoGridBodyMax)
		}
	}
	return "", ""
}

// CompilePhotoGrid compiles a photo_grid payload as a shape grid; a bound
// layout takes it first (CompileOnLayout).
func CompilePhotoGrid(in Input) (*deckinput.SlideInput, []SourceLink, error) {
	items := photoGridItems(in.Body)
	if field, _ := PhotoGridOverBudget(in.Body); field != "" || in.wantsContent() {
		return photoGridBullets(in, items)
	}
	slide := &deckinput.SlideInput{SlideType: "content", LayoutID: "blank-title"}
	links := titleLink(slide, in)
	var pics, words []*deckinput.GridCellInput
	for i, it := range items {
		raw := fmt.Sprintf("%s.shape_grid.rows[%%d].cells[%d]", in.rawSlide(), i)
		sem := fmt.Sprintf("%s.items[%d]", in.semSlide(), i)
		if it.Image != nil {
			pics = append(pics, &deckinput.GridCellInput{Image: &jsonschema.GridImageInput{
				Path: it.Image.Path, URL: it.Image.URL, Alt: firstNonEmpty(it.Image.Alt, it.Heading), Fit: it.Image.Fit, FocalPoint: it.Image.FocalPoint,
			}})
			links = append(links, SourceLink{RawPath: fmt.Sprintf(raw, 0) + ".image", SemanticPath: sem + ".image"})
		} else {
			// A missing picture is a pale block, so the draft still reads as a grid.
			pics = append(pics, &deckinput.GridCellInput{Shape: &deckinput.ShapeSpecInput{Geometry: "rect", Fill: json.RawMessage(`"lt2"`)}})
		}
		paras := []regionParagraph{{Content: it.Heading, Bold: true}}
		if it.Body != "" {
			paras = append(paras, regionParagraph{Content: it.Body})
		}
		words = append(words, textCell(paras, "t"))
		links = append(links, SourceLink{RawPath: fmt.Sprintf(raw, 1) + ".shape.text", SemanticPath: sem + ".heading"})
	}
	slide.ShapeGrid = &deckinput.ShapeGridInput{
		Columns: json.RawMessage(fmt.Sprint(len(items))),
		Rows:    []deckinput.GridRowInput{{Flex: 3, Cells: pics}, {Flex: 2, Cells: words}},
	}
	links = append(links, applyTakeaway(slide, in)...)
	return slide, links, nil
}

// photoGridBullets keeps the items as "heading: body" bullets when the grid
// cannot hold them.
func photoGridBullets(in Input, items []photoGridItem) (*deckinput.SlideInput, []SourceLink, error) {
	var bullets []string
	for _, it := range items {
		line := it.Heading
		if it.Body != "" {
			if line != "" {
				line += ": "
			}
			line += it.Body
		}
		if line != "" {
			bullets = append(bullets, line)
		}
	}
	if len(bullets) == 0 {
		return CompileFallback(in)
	}
	return bulletFallback(in, "items", bullets)
}
