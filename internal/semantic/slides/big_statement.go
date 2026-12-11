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
// it; otherwise the compiler sets the sentence as a pull-quote (context as its
// attribution, image as its picture column), or in a one-cell shape grid when
// there is no context for the quote's attribution.

const (
	bigStatementMax        = 220
	bigStatementContextMax = 60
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

// BigStatementPattern is the pattern a payload compiles to: pull-quote when
// the statement has a context line for its attribution and fits the budgets,
// else "" (a plain block, or bullets).
func BigStatementPattern(body map[string]any) string {
	if v := bigStatementFrom(body); v.Statement != "" && v.Context != "" && BigStatementOverBudget(body) == "" {
		return "pull-quote"
	}
	return ""
}

// CompileBigStatement compiles a big_statement payload without a bound layout
// (CompileOnLayout takes the bound case first).
func CompileBigStatement(in Input) (*deckinput.SlideInput, []SourceLink, error) {
	v := bigStatementFrom(in.Body)
	if v.Statement == "" || in.wantsContent() || BigStatementOverBudget(in.Body) != "" {
		return bigStatementBullets(in, v)
	}
	if v.Context != "" {
		return bigStatementPullQuote(in, v)
	}

	text, err := json.Marshal(map[string]any{
		"paragraphs":     []map[string]any{{"content": v.Statement, "bold": true}},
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
	links = append(links, applyTakeaway(slide, in)...)
	return slide, links, nil
}

// bigStatementPullQuote sets the statement as a pull-quote: the context is its
// attribution and the picture, when given, its picture column.
func bigStatementPullQuote(in Input, v bigStatement) (*deckinput.SlideInput, []SourceLink, error) {
	values := map[string]any{"quote": v.Statement, "attribution": v.Context}
	if v.Image != nil {
		values["image"] = &jsonschema.GridImageInput{
			Path: v.Image.Path, URL: v.Image.URL, Alt: firstNonEmpty(v.Image.Alt, v.Statement), Fit: v.Image.Fit, FocalPoint: v.Image.FocalPoint,
		}
	}
	encoded, err := json.Marshal(values)
	if err != nil {
		return nil, nil, fmt.Errorf("marshal pull-quote values: %w", err)
	}
	slide, links := patternSlide(in, "pull-quote", encoded)
	links = append(links,
		SourceLink{RawPath: in.rawSlide() + ".pattern.values.quote", SemanticPath: in.semSlide() + ".statement"},
		SourceLink{RawPath: in.rawSlide() + ".pattern.values.attribution", SemanticPath: in.semSlide() + ".context"},
	)
	if v.Image != nil {
		links = append(links, SourceLink{RawPath: in.rawSlide() + ".pattern.values.image", SemanticPath: in.semSlide() + ".image"})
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
