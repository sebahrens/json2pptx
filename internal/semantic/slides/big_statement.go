package slides

import (
	"encoding/json"
	"fmt"

	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/jsonschema"
)

// Big-statement slides (go-slide-creator-e7e9k).
//
// One large sentence and a short line of context or attribution, optionally
// beside a picture: the "what we believe" page of a corporate deck. A template
// that binds a layout to the kind (slots statement, context, image) renders on
// it; otherwise the compiler sets the sentence in a one-cell shape grid with
// the context as a plain line under it and the image as its picture column.
// The context is never set as a quote attribution: a pull-quote draws quotation
// marks and an em dash, which says a person said it (go-slide-creator-2ux8b).

const (
	bigStatementMax        = 220
	bigStatementContextMax = 140
)

// bigStatement is the resolved payload.
type bigStatement struct {
	Statement string
	Context   string
	Image     *imageCaseImage
}

func bigStatementFrom(body map[string]any) bigStatement {
	return bigStatement{
		Statement: strField(body, "statement"),
		Context:   strField(body, "context"),
		Image:     imageCaseImageFrom(body),
	}
}

// BigStatementOverBudget explains why a statement cannot take the large type,
// or "" when it fits.
func BigStatementOverBudget(body map[string]any) string {
	v := bigStatementFrom(body)
	switch {
	case runeLen(v.Statement) > bigStatementMax:
		return fmt.Sprintf("statement is %d characters; the large type holds %d", runeLen(v.Statement), bigStatementMax)
	case runeLen(v.Context) > bigStatementContextMax:
		return fmt.Sprintf("context is %d characters; its line holds %d", runeLen(v.Context), bigStatementContextMax)
	}
	return ""
}

// BigStatementPattern is the pattern a payload compiles to: none. The
// statement is a plain block (or bullets over budget), not a pull-quote.
func BigStatementPattern(map[string]any) string { return "" }

// CompileBigStatement compiles a big_statement payload without a bound layout
// (CompileOnLayout takes the bound case first).
func CompileBigStatement(in Input) (*deckinput.SlideInput, []SourceLink, error) {
	v := bigStatementFrom(in.Body)
	if v.Statement == "" || in.wantsContent() || BigStatementOverBudget(in.Body) != "" {
		return bigStatementBullets(in, v)
	}
	paragraphs := []map[string]any{{"content": v.Statement, "bold": true}}
	if v.Context != "" {
		paragraphs[0]["space_after"] = 12
		paragraphs = append(paragraphs, map[string]any{"content": v.Context, "color": "dk1", "alpha": 75})
	}
	text, err := json.Marshal(map[string]any{
		"paragraphs":     paragraphs,
		"align":          "l",
		"vertical_align": "m",
	})
	if err != nil {
		return nil, nil, fmt.Errorf("marshal big statement text: %w", err)
	}
	statement := &deckinput.GridCellInput{Shape: &deckinput.ShapeSpecInput{
		Geometry: "rect", TypeScale: "presentation", Fill: json.RawMessage(`"none"`), Text: text,
	}}
	slide := &deckinput.SlideInput{SlideType: "content", LayoutID: "blank-title"}
	links := titleLink(slide, in)
	grid := &deckinput.ShapeGridInput{Columns: json.RawMessage("1")}
	cells := []*deckinput.GridCellInput{statement}
	if v.Image != nil {
		cells = append(cells, &deckinput.GridCellInput{Image: &jsonschema.GridImageInput{
			Path: v.Image.Path, URL: v.Image.URL, Alt: firstNonEmpty(v.Image.Alt, v.Statement), Fit: v.Image.Fit, FocalPoint: v.Image.FocalPoint,
		}})
		grid.Columns = json.RawMessage("[3,2]")
		links = append(links, SourceLink{RawPath: in.rawSlide() + ".shape_grid.rows[0].cells[1].image", SemanticPath: in.semSlide() + ".image"})
	}
	grid.Rows = []deckinput.GridRowInput{{Cells: cells}}
	slide.ShapeGrid = grid
	links = append(links, SourceLink{
		RawPath:      in.rawSlide() + ".shape_grid.rows[0].cells[0].shape.text",
		SemanticPath: in.semSlide() + ".statement",
	})
	if v.Context != "" {
		links = append(links, SourceLink{
			RawPath:      in.rawSlide() + ".shape_grid.rows[0].cells[0].shape.text",
			SemanticPath: in.semSlide() + ".context",
		})
	}
	links = append(links, applyTakeaway(slide, in)...)
	return slide, links, nil
}

// bigStatementBullets keeps an over-long statement and its context as text.
func bigStatementBullets(in Input, v bigStatement) (*deckinput.SlideInput, []SourceLink, error) {
	var bullets []string
	for _, s := range []string{v.Statement, v.Context} {
		if s != "" {
			bullets = append(bullets, s)
		}
	}
	if len(bullets) == 0 {
		return CompileFallback(in)
	}
	return bulletFallback(in, "statement", bullets)
}
