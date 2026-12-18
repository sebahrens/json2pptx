package slides

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/sebahrens/json2pptx/internal/deckinput"
)

// The generic n-part framework (go-slide-creator-y6wo8). A named framework
// with parts the kind does not know (three lines of defence, the five
// elements of a risk framework, a seven-part model) had no kind: the agent
// reached for architecture and drew flat bars. framework: parts takes any
// number of named parts, each with a one-line description, and draws them as
// labeled rows: the part's name on a tab pointing into its description, one
// row per part, so the row count follows the content.

const (
	// frameworkPartsMin and frameworkPartsMax mirror labeled-rows' row bounds.
	frameworkPartsMin = 2
	frameworkPartsMax = 6
	// frameworkPartNameMax and frameworkPartDescMax mirror its label and body
	// budgets.
	frameworkPartNameMax = 24
	frameworkPartDescMax = 300
)

// frameworkPart is one named part with its description.
type frameworkPart struct {
	Name        string
	Description string
}

// frameworkPartsField names the payload key the parts come from.
func frameworkPartsField(map[string]any) string { return "parts" }

// frameworkPartsList resolves the parts of a framework: parts. A part is an
// object with a name (or label, title, heading) and a description (or detail,
// summary, body, text), or a string "Name: description". Entries with no name
// are dropped.
func frameworkPartsList(body map[string]any) []frameworkPart {
	raw, _ := body["parts"].([]any)
	var out []frameworkPart
	for _, e := range raw {
		switch t := e.(type) {
		case string:
			if s := strings.TrimSpace(t); s != "" {
				name, desc := splitTierDetail(s)
				out = append(out, frameworkPart{Name: name, Description: desc})
			}
		case map[string]any:
			name := firstNonEmpty(strField(t, "name"), strField(t, "label"), strField(t, "title"), strField(t, "heading"))
			if name == "" {
				continue
			}
			desc := firstNonEmpty(strField(t, "description"), strField(t, "detail"), strField(t, "summary"), strField(t, "body"), strField(t, "text"))
			if desc == "" {
				desc = strings.Join(frameworkItems(t["items"]), "; ")
			}
			out = append(out, frameworkPart{Name: name, Description: desc})
		}
	}
	return out
}

// frameworkPartsOverBudget explains why the parts cannot be drawn as rows, or
// "" when they fit.
func frameworkPartsOverBudget(body map[string]any) string {
	parts := frameworkPartsList(body)
	if len(parts) == 0 {
		return ""
	}
	if len(parts) < frameworkPartsMin || len(parts) > frameworkPartsMax {
		return fmt.Sprintf("has %d parts; %d–%d draw as rows (split a longer framework across two slides)", len(parts), frameworkPartsMin, frameworkPartsMax)
	}
	for i, p := range parts {
		if n := runeLen(p.Name); n > frameworkPartNameMax {
			return fmt.Sprintf("part %d's name is %d characters; a part's name holds %d", i+1, n, frameworkPartNameMax)
		}
		if n := runeLen(p.Description); n > frameworkPartDescMax {
			return fmt.Sprintf("part %d's description is %d characters; a part's description holds %d", i+1, n, frameworkPartDescMax)
		}
		if p.Description == "" {
			return fmt.Sprintf("part %d (%s) has no description; every part carries a line saying what it is", i+1, p.Name)
		}
	}
	return ""
}

// labeledRowsRow and labeledRowsValues mirror patterns.LabeledRowsValues.
type labeledRowsRow struct {
	Label string `json:"label"`
	Body  string `json:"body"`
}

type labeledRowsValues struct {
	Rows []labeledRowsRow `json:"rows"`
}

// compileFrameworkParts draws the parts as labeled rows, or as one bullet per
// part when they do not fit the rows' budgets.
func compileFrameworkParts(in Input) (*deckinput.SlideInput, []SourceLink, error) {
	parts := frameworkPartsList(in.Body)
	if in.wantsContent() || len(parts) == 0 || frameworkPartsOverBudget(in.Body) != "" {
		bullets := make([]string, 0, len(parts))
		for _, p := range parts {
			if p.Description == "" {
				bullets = append(bullets, p.Name)
				continue
			}
			bullets = append(bullets, p.Name+" — "+p.Description)
		}
		if len(bullets) == 0 {
			return CompileFallback(in)
		}
		return contentFallback(in, frameworkPartsField(in.Body), bullets)
	}
	values := labeledRowsValues{Rows: make([]labeledRowsRow, len(parts))}
	for i, p := range parts {
		values.Rows[i] = labeledRowsRow{Label: p.Name, Body: p.Description}
	}
	encoded, err := json.Marshal(values)
	if err != nil {
		return nil, nil, fmt.Errorf("marshal labeled-rows values: %w", err)
	}
	slide, links := patternSlide(in, "labeled-rows", encoded)
	field := frameworkPartsField(in.Body)
	links = append(links, SourceLink{RawPath: in.rawSlide() + ".pattern.values.rows", SemanticPath: in.semSlide() + "." + field})
	for i := range parts {
		links = append(links,
			SourceLink{RawPath: fmt.Sprintf("%s.pattern.values.rows[%d].label", in.rawSlide(), i), SemanticPath: fmt.Sprintf("%s.%s[%d].name", in.semSlide(), field, i)},
			SourceLink{RawPath: fmt.Sprintf("%s.pattern.values.rows[%d].body", in.rawSlide(), i), SemanticPath: fmt.Sprintf("%s.%s[%d].description", in.semSlide(), field, i)},
		)
	}
	links = append(links, applyTakeaway(slide, in)...)
	return slide, links, nil
}
