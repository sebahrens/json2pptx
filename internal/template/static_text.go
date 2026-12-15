package template

import (
	"encoding/xml"
	"fmt"
	"sort"
	"strings"

	"github.com/sebahrens/json2pptx/internal/types"
)

// Static text boxes (go-slide-creator-5va5s, -tt9qx).
//
// Designer infographic, hub, cover and closing layouts keep their words in
// plain text boxes drawn on the layout. They are not placeholders, so a slide
// cannot fill them and nothing about them reached the layout metadata.
// StaticTextBoxes lists them; the generator turns the ones a slide fills into
// placeholders of the output layout (so the layout's sample text stops
// rendering and the slide's text takes its place, in the same geometry and
// style).

// Size thresholds (hundredths of a point) of the role guess.
const (
	staticTitleMinSize = 2800
	staticLabelMaxSize = 2000
	staticLabelMaxLen  = 48
)

type staticSpXML struct {
	NvSpPr struct {
		CNvPr struct {
			ID   int    `xml:"id,attr"`
			Name string `xml:"name,attr"`
		} `xml:"cNvPr"`
		NvPr struct {
			Ph *struct{} `xml:"ph"`
		} `xml:"nvPr"`
	} `xml:"nvSpPr"`
	SpPr struct {
		Xfrm *struct {
			Rot int64 `xml:"rot,attr"`
			Off *struct {
				X int64 `xml:"x,attr"`
				Y int64 `xml:"y,attr"`
			} `xml:"off"`
			Ext *struct {
				CX int64 `xml:"cx,attr"`
				CY int64 `xml:"cy,attr"`
			} `xml:"ext"`
		} `xml:"xfrm"`
	} `xml:"spPr"`
	TxBody *struct {
		LstStyle struct {
			Lvl1 struct {
				DefRPr struct {
					Sz int `xml:"sz,attr"`
				} `xml:"defRPr"`
			} `xml:"lvl1pPr"`
		} `xml:"lstStyle"`
		Paras []struct {
			Runs []struct {
				T   string `xml:"t"`
				RPr *struct {
					Sz int `xml:"sz,attr"`
				} `xml:"rPr"`
			} `xml:"r"`
			Fields []struct{} `xml:"fld"`
		} `xml:"p"`
	} `xml:"txBody"`
}

type staticTreeXML struct {
	CSld struct {
		SpTree struct {
			Sps []staticSpXML `xml:"sp"`
		} `xml:"spTree"`
	} `xml:"cSld"`
}

// StaticTextBoxes lists the text boxes a layout part draws itself, in reading
// order (top to bottom, then left to right, boxes within a quarter of the
// larger box height counting as one row). A box with no words, one that holds
// a field (date, slide number) and a rotated one are left out. slotTaken names
// ids the layout's placeholders already answer to.
func StaticTextBoxes(layoutXML []byte, slotTaken map[string]bool) []types.StaticTextBox {
	var tree staticTreeXML
	if err := xml.Unmarshal(layoutXML, &tree); err != nil {
		return nil
	}
	var out []types.StaticTextBox
	for _, sp := range tree.CSld.SpTree.Sps {
		x := sp.SpPr.Xfrm
		if sp.NvSpPr.NvPr.Ph != nil || sp.TxBody == nil || x == nil || x.Off == nil || x.Ext == nil || x.Rot != 0 {
			continue
		}
		var text []string
		size, field := 0, false
		for _, p := range sp.TxBody.Paras {
			field = field || len(p.Fields) > 0
			var line strings.Builder
			for _, r := range p.Runs {
				line.WriteString(r.T)
				if r.RPr != nil {
					size = max(size, r.RPr.Sz)
				}
			}
			if t := strings.TrimSpace(line.String()); t != "" {
				text = append(text, t)
			}
		}
		if len(text) == 0 || field {
			continue
		}
		if size == 0 {
			size = sp.TxBody.LstStyle.Lvl1.DefRPr.Sz // runs that set no size take the list style's
		}
		out = append(out, types.StaticTextBox{
			Name: sp.NvSpPr.CNvPr.Name, ShapeID: sp.NvSpPr.CNvPr.ID, FontSize: size,
			Text:   strings.Join(text, "\n"),
			Bounds: types.BoundingBox{X: x.Off.X, Y: x.Off.Y, Width: x.Ext.CX, Height: x.Ext.CY},
		})
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i].Bounds, out[j].Bounds
		if row := max(a.Height, b.Height) / 4; a.Y-b.Y > row || b.Y-a.Y > row {
			return a.Y < b.Y
		}
		return a.X < b.X
	})
	seen := map[string]int{}
	for i := range out {
		out[i].Slot = staticSlug(out[i].Name)
		seen[out[i].Slot]++
	}
	for i := range out {
		if seen[out[i].Slot] > 1 || slotTaken[out[i].Slot] {
			out[i].Slot = fmt.Sprintf("%s_%d", out[i].Slot, out[i].ShapeID)
		}
		out[i].Index = types.StaticIndexBase + i
		out[i].Role = staticRole(out[i])
	}
	return out
}

// staticSlug is a shape name as a slot name: lower case words joined by
// underscores ("Text Box 12" is "text_box_12"); a nameless shape is "text".
func staticSlug(name string) string {
	f := strings.FieldsFunc(strings.ToLower(name), func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9')
	})
	if len(f) == 0 {
		return "text"
	}
	return strings.Join(f, "_")
}

// staticRole guesses what a static box is by its type size and its words: a
// headline-sized box is the title, a short small one a label, the rest body.
func staticRole(b types.StaticTextBox) string {
	switch {
	case b.FontSize >= staticTitleMinSize:
		return types.StaticRoleTitle
	case b.FontSize > 0 && b.FontSize <= staticLabelMaxSize && len([]rune(b.Text)) <= staticLabelMaxLen:
		return types.StaticRoleLabel
	}
	return types.StaticRoleBody
}

// placeholderIDSet is the set of ids a layout's placeholders answer to.
func placeholderIDSet(phs []types.PlaceholderInfo) map[string]bool {
	out := make(map[string]bool, len(phs))
	for _, ph := range phs {
		out[ph.ID] = true
	}
	return out
}
