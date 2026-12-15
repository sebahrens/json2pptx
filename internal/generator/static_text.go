package generator

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/types"
)

// Static text boxes the slides fill (go-slide-creator-5va5s, -tt9qx).
//
// A layout's own text box (a p:sp that is no placeholder) renders on every
// slide of the layout; a slide cannot hide it. To replace its words the engine
// turns the box into a placeholder of the OUTPUT layout: same frame, same
// body properties, and a list style carrying the type the box's own first
// paragraph and run set. A layout placeholder draws nothing on a slide that
// does not carry it, so the sample words stop showing; each slide that fills
// the box then holds a placeholder that inherits geometry and style from it
// and carries the author's words. A slide that leaves the box alone keeps it
// as the layout drew it (its placeholder is not cleared). Nothing about the
// slide's other shapes or the layout's artwork changes.

var (
	staticNvPrSelfRE = regexp.MustCompile(`<p:nvPr([^>]*?)/>`)
	staticNvPrOpenRE = regexp.MustCompile(`<p:nvPr([^>/]*)>`)
	staticLstStyleRE = regexp.MustCompile(`(?s)<a:lstStyle\s*/>|<a:lstStyle>.*?</a:lstStyle>`)
	staticLvl1RE     = regexp.MustCompile(`(?s)<a:lvl1pPr([^>]*?)(?:/>|>(.*?)</a:lvl1pPr>)`)
	staticDefRPrRE   = regexp.MustCompile(`(?s)<a:defRPr([^>]*?)(?:/>|>(.*?)</a:defRPr>)`)
	staticFirstPRE   = regexp.MustCompile(`(?s)<a:p>\s*<a:pPr([^>]*?)(?:/>|>(.*?)</a:pPr>)`)
	staticFirstRunRE = regexp.MustCompile(`(?s)<a:r>\s*<a:rPr([^>]*?)(?:/>|>(.*?)</a:rPr>)`)
	staticAttrRE     = regexp.MustCompile(`([\w:]+)="([^"]*)"`)
	staticBulletRE   = regexp.MustCompile(`<a:bu(?:None|Char|AutoNum|Blip)\b`)
	staticShapeIDRE  = regexp.MustCompile(`<p:cNvPr id="(\d+)"`)
	staticNameRE     = regexp.MustCompile(`<p:cNvPr id="(\d+)" name="[^"]*"`)
)

// promoteStaticText turns the static text boxes that slides address as idx:N
// (N from types.StaticIndexBase) into placeholders of their layout parts. It
// runs once, before any slide is built, and sees every slide: the indices
// count the boxes of the layout as the template draws it.
func (ctx *singlePassContext) promoteStaticText() {
	wanted := map[string]map[int]bool{}
	for _, spec := range ctx.slideSpecs {
		for _, c := range spec.Content {
			n, ok := staticIndexOf(c.PlaceholderID)
			if !ok {
				continue
			}
			if wanted[spec.LayoutID] == nil {
				wanted[spec.LayoutID] = map[int]bool{}
			}
			wanted[spec.LayoutID][n] = true
		}
	}
	for layoutID, idxs := range wanted {
		data, err := ctx.readLayoutFile(layoutID)
		if err != nil {
			continue
		}
		layoutXML := string(data)
		for _, box := range template.StaticTextBoxes(data, nil) {
			if !idxs[box.Index] {
				continue
			}
			layoutXML = promoteStaticBox(layoutXML, box.ShapeID, box.Index)
		}
		if ctx.syntheticFiles == nil {
			ctx.syntheticFiles = map[string][]byte{}
		}
		ctx.syntheticFiles[LayoutPath(layoutID)] = []byte(layoutXML)
	}
}

// staticIndexOf reads an "idx:N" placeholder id that addresses a static box.
func staticIndexOf(id string) (int, bool) {
	rest, ok := strings.CutPrefix(id, "idx:")
	if !ok {
		return 0, false
	}
	n, err := strconv.Atoi(rest)
	return n, err == nil && n >= types.StaticIndexBase
}

// promoteStaticBox rewrites the layout's p:sp with the shape id into a body
// placeholder with the index. A part with no such shape is returned as it was.
func promoteStaticBox(layoutXML string, shapeID, idx int) string {
	return pptx.ShapeElementRE.ReplaceAllStringFunc(layoutXML, func(sp string) string {
		m := staticShapeIDRE.FindStringSubmatch(sp)
		if m == nil || m[1] != strconv.Itoa(shapeID) || strings.Contains(sp, "<p:ph") {
			return sp
		}
		ph := fmt.Sprintf(`<p:ph type="body" sz="quarter" idx="%d"/>`, idx)
		// A name of its own: the box's designer name ("Title Placeholder 1")
		// must not make it the slide's title.
		sp = staticNameRE.ReplaceAllString(sp, fmt.Sprintf(`<p:cNvPr id="$1" name="static_text_%d"`, idx-types.StaticIndexBase+1))
		switch {
		case staticNvPrSelfRE.MatchString(sp):
			sp = staticNvPrSelfRE.ReplaceAllString(sp, `<p:nvPr$1>`+ph+`</p:nvPr>`)
		case staticNvPrOpenRE.MatchString(sp):
			sp = staticNvPrOpenRE.ReplaceAllString(sp, `<p:nvPr$1>`+ph)
		default:
			return sp
		}
		return withStaticListStyle(sp)
	})
}

// withStaticListStyle sets the shape's level-1 list style to what its first
// paragraph and first run declare, over what its own list style declared, so a
// placeholder built from the box types like the box did: the master's bullets
// and indents are switched off, and a size or colour set on the run (not in
// the list style) is kept.
func withStaticListStyle(sp string) string {
	loc := staticLstStyleRE.FindStringIndex(sp)
	if loc == nil {
		return sp
	}
	oldInner := ""
	if m := strings.TrimSpace(sp[loc[0]:loc[1]]); strings.HasPrefix(m, "<a:lstStyle>") {
		oldInner = strings.TrimSuffix(strings.TrimPrefix(m, "<a:lstStyle>"), "</a:lstStyle>")
	}
	var oldAttrs, oldKids, oldRAttrs, oldRKids, rest string
	rest = oldInner
	if m := staticLvl1RE.FindStringSubmatch(oldInner); m != nil {
		oldAttrs, oldKids = m[1], m[2]
		rest = strings.Replace(oldInner, m[0], "", 1)
		if d := staticDefRPrRE.FindStringSubmatch(oldKids); d != nil {
			oldRAttrs, oldRKids = d[1], d[2]
			oldKids = strings.Replace(oldKids, d[0], "", 1)
		}
	}
	pAttrs, pKids := oldAttrs, oldKids
	if m := staticFirstPRE.FindStringSubmatch(sp); m != nil {
		pAttrs = mergeStaticAttrs(oldAttrs, m[1], "lvl")
		if strings.TrimSpace(m[2]) != "" {
			pKids = staticDefRPrRE.ReplaceAllString(m[2], "")
		}
	}
	rAttrs, rKids := oldRAttrs, oldRKids
	if m := staticFirstRunRE.FindStringSubmatch(sp); m != nil {
		rAttrs = mergeStaticAttrs(oldRAttrs, m[1], "dirty", "smtClean", "err")
		if strings.TrimSpace(m[2]) != "" {
			rKids = m[2]
		}
	}
	if !strings.Contains(pAttrs, "marL=") {
		pAttrs += ` marL="0"`
	}
	if !strings.Contains(pAttrs, "indent=") {
		pAttrs += ` indent="0"`
	}
	if !staticBulletRE.MatchString(pKids) {
		pKids += `<a:buNone/>`
	}
	lvl1 := `<a:lvl1pPr` + pAttrs + `>` + pKids + `<a:defRPr` + rAttrs + `>` + rKids + `</a:defRPr></a:lvl1pPr>`
	return sp[:loc[0]] + `<a:lstStyle>` + lvl1 + rest + `</a:lstStyle>` + sp[loc[1]:]
}

// mergeStaticAttrs overlays the attributes of top on those of base (both as
// written inside a start tag), leaving out the names in drop, and returns
// them as a start-tag tail with a leading space.
func mergeStaticAttrs(base, top string, drop ...string) string {
	var order []string
	vals := map[string]string{}
	for _, s := range []string{base, top} {
		for _, m := range staticAttrRE.FindAllStringSubmatch(s, -1) {
			if _, seen := vals[m[1]]; !seen {
				order = append(order, m[1])
			}
			vals[m[1]] = m[2]
		}
	}
	var b strings.Builder
	for _, k := range order {
		skip := false
		for _, d := range drop {
			skip = skip || k == d
		}
		if !skip {
			fmt.Fprintf(&b, ` %s="%s"`, k, vals[k])
		}
	}
	return b.String()
}
