package template_test

import (
	"encoding/xml"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/testutil"
)

type bulletLevel struct {
	XMLName xml.Name
	Margin  int64 `xml:"marL,attr"`
	Indent  int64 `xml:"indent,attr"`
}

// Parent and child bullets must have distinct text origins. Paragraph lvl alone
// does not prove visible hierarchy when list styles override the master, so
// every shipped master body style and every layout-local list style must step
// the text origin right at each level, with a hanging bullet.
func TestNativeBulletLevelsHaveVisibleIndentation(t *testing.T) {
	levelName := regexp.MustCompile(`^lvl[1-9]pPr$`)
	check := func(where string, all []bulletLevel, skipZeroMargin bool) []bulletLevel {
		t.Helper()
		var levels []bulletLevel
		for _, l := range all {
			if levelName.MatchString(l.XMLName.Local) && !(skipZeroMargin && l.Margin == 0) {
				levels = append(levels, l)
			}
		}
		var prev int64 = -1
		for _, level := range levels {
			if level.Margin <= prev {
				t.Errorf("%s/%s: text origin %d does not step right of the previous level (%d)", where, level.XMLName.Local, level.Margin, prev)
			}
			if level.Indent >= 0 {
				t.Errorf("%s/%s: indent=%d; bullets must hang left of their text", where, level.XMLName.Local, level.Indent)
			}
			prev = level.Margin
		}
		return levels
	}
	for _, name := range testutil.AllBuiltinTemplateNames() {
		parts := testutil.ReadZipFiles(t, filepath.Join("..", "..", "templates", name+".pptx"))
		var names []string
		for part := range parts {
			names = append(names, part)
		}
		sort.Strings(names)
		masters, layouts := 0, 0
		for _, part := range names {
			switch {
			case strings.HasPrefix(part, "ppt/slideMasters/slideMaster") && strings.HasSuffix(part, ".xml"):
				var doc struct {
					Body struct {
						Levels []bulletLevel `xml:",any"`
					} `xml:"txStyles>bodyStyle"`
				}
				if err := xml.Unmarshal(parts[part], &doc); err != nil {
					t.Fatal(err)
				}
				if levels := check(name+"/"+part, doc.Body.Levels, false); len(levels) < 2 {
					t.Errorf("%s/%s: body style declares %d levels", name, part, len(levels))
				}
				masters++
			case strings.HasPrefix(part, "ppt/slideLayouts/slideLayout") && strings.HasSuffix(part, ".xml"):
				var doc struct {
					Shapes []struct {
						Text struct {
							Style struct {
								Levels []bulletLevel `xml:",any"`
							} `xml:"lstStyle"`
						} `xml:"txBody"`
					} `xml:"cSld>spTree>sp"`
				}
				if err := xml.Unmarshal(parts[part], &doc); err != nil {
					t.Fatal(err)
				}
				for _, shape := range doc.Shapes {
					check(name+"/"+part, shape.Text.Style.Levels, true)
				}
				layouts++
			}
		}
		if masters == 0 || layouts == 0 {
			t.Errorf("%s: reviewed masters=%d layouts=%d", name, masters, layouts)
		}
	}
}
