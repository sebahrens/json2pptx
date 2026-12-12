package template

import (
	"bytes"
	"encoding/xml"
	"io"
	"strings"
)

// cloneBlankTitleLayout derives the synthesized "Blank + Title" layout from a
// real layout's XML instead of drawing a bare one (go-slide-creator-l8gyj): the
// title, footer, slide-number and date placeholders stay, every other
// placeholder (body, content, picture, chart, table, subtitle) goes, and
// everything the designer drew into the layout stays: background, logo,
// accent bars and any static text. A deck on the synthesized layout then wears
// the same brand as the template's own content slides.
//
// It reports false when the XML cannot be scanned; the caller then falls back
// to the generated bare layout.
func cloneBlankTitleLayout(base []byte) ([]byte, bool) {
	out := stripPlaceholders(base, keptPlaceholderType)
	if out == nil {
		return nil, false
	}
	return renameLayoutCSld(out, "Blank + Title"), true
}

// stripPlaceholders returns raw without the placeholder shapes whose type keep
// rejects, or nil when the XML cannot be scanned.
func stripPlaceholders(raw []byte, keep func(phType string) bool) []byte {
	cuts, ok := contentPlaceholderSpans(raw, keep)
	if !ok {
		return nil
	}
	var out bytes.Buffer
	pos := 0
	for _, c := range cuts {
		out.Write(raw[pos:c[0]])
		pos = c[1]
	}
	out.Write(raw[pos:])
	return out.Bytes()
}

// contentPlaceholderSpans returns the byte ranges of the spTree children that
// are placeholders keep rejects (blank-title keeps title / footer / slide
// number / date).
func contentPlaceholderSpans(raw []byte, keep func(phType string) bool) ([][2]int, bool) {
	dec := xml.NewDecoder(bytes.NewReader(raw))
	dec.Strict = false
	var (
		stack   []string
		cuts    [][2]int
		spDepth = -1 // stack length with spTree on top
		childAt int
		isPh    bool
		phType  string
		inChild bool
		sawTree bool
	)
	for {
		before := dec.InputOffset()
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, false
		}
		switch t := tok.(type) {
		case xml.StartElement:
			stack = append(stack, t.Name.Local)
			switch {
			case t.Name.Local == "spTree" && spDepth < 0:
				spDepth = len(stack)
				sawTree = true
			case spDepth > 0 && len(stack) == spDepth+1 && !inChild:
				switch t.Name.Local {
				case "sp", "pic", "graphicFrame", "grpSp", "cxnSp":
					inChild = true
					childAt = int(before)
					isPh, phType = false, ""
				}
			case inChild && t.Name.Local == "ph" && len(stack) == spDepth+4 && stack[len(stack)-2] == "nvPr":
				isPh = true
				for _, a := range t.Attr {
					if a.Name.Local == "type" {
						phType = a.Value
					}
				}
			}
		case xml.EndElement:
			if inChild && len(stack) == spDepth+1 {
				inChild = false
				if isPh && !keep(phType) {
					cuts = append(cuts, [2]int{childAt, int(dec.InputOffset())})
				}
			}
			stack = stack[:len(stack)-1]
		}
	}
	return cuts, sawTree
}

// keptPlaceholderType reports the placeholder types a blank-title layout keeps.
func keptPlaceholderType(t string) bool {
	switch t {
	case "title", "ctrTitle", "ftr", "sldNum", "dt":
		return true
	}
	return false
}

// renameLayoutCSld sets the name attribute of the layout's p:cSld.
func renameLayoutCSld(raw []byte, name string) []byte {
	i := bytes.Index(raw, []byte("<p:cSld"))
	if i < 0 {
		return raw
	}
	j := bytes.IndexByte(raw[i:], '>')
	if j < 0 {
		return raw
	}
	tag := string(raw[i : i+j])
	selfClose := strings.HasSuffix(tag, "/")
	tag = strings.TrimSuffix(tag, "/")
	if k := strings.Index(tag, ` name="`); k >= 0 {
		rest := tag[k+7:]
		if e := strings.IndexByte(rest, '"'); e >= 0 {
			tag = tag[:k] + ` name="` + xmlEscapeAttr(name) + `"` + rest[e+1:]
		}
	} else {
		tag += ` name="` + xmlEscapeAttr(name) + `"`
	}
	if selfClose {
		tag += "/"
	}
	res := append([]byte{}, raw[:i]...)
	res = append(res, tag...)
	return append(res, raw[i+j:]...)
}

// brandedBlankTitle clones the base layout (XML and rels) into a blank-title
// layout. It returns nil bytes when the base cannot be read or the clone does
// not keep exactly wantPlaceholders placeholders, so the metadata built from
// the base layout still describes the file.
func brandedBlankTitle(reader *Reader, baseLayoutID string, wantPlaceholders int) (xmlBytes, relsBytes []byte) {
	if reader == nil || baseLayoutID == "" {
		return nil, nil
	}
	base, err := reader.ReadFile("ppt/slideLayouts/" + baseLayoutID + ".xml")
	if err != nil {
		return nil, nil
	}
	rels, err := reader.ReadFile("ppt/slideLayouts/_rels/" + baseLayoutID + ".xml.rels")
	if err != nil {
		return nil, nil
	}
	cloned, ok := cloneBlankTitleLayout(base)
	if !ok || bytes.Count(cloned, []byte("<p:ph")) != wantPlaceholders {
		return nil, nil
	}
	return cloned, rels
}
