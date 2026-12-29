package template

import (
	"encoding/xml"
	"fmt"

	"github.com/sebahrens/json2pptx/internal/types"
)

// decorDocument reads only the visible, non-placeholder geometry needed for
// content exclusion. Decor and art regions ignore line-only shapes: a separator
// or guide line is not an opaque panel that needs the whole content column.
// The lines are read separately (parseRuleRegions) as rules.
type decorDocument struct {
	Shapes     []decorShape     `xml:"cSld>spTree>sp"`
	Pictures   []decorPicture   `xml:"cSld>spTree>pic"`
	Groups     []decorGroup     `xml:"cSld>spTree>grpSp"`
	Connectors []decorConnector `xml:"cSld>spTree>cxnSp"`
}

// decorTree is the drawable content of a shape tree or of a group inside it.
// Connectors (cxnSp) are lines: decor and art regions skip them, rules read them.
type decorTree struct {
	Shapes     []decorShape     `xml:"sp"`
	Pictures   []decorPicture   `xml:"pic"`
	Groups     []decorGroup     `xml:"grpSp"`
	Connectors []decorConnector `xml:"cxnSp"`
}

// decorConnector is a connector shape (a straight rule between two points).
type decorConnector struct {
	Properties struct {
		Xfrm *transformXML `xml:"xfrm"`
	} `xml:"spPr"`
}

// decorGroup is a group shape: its children are placed through the group's
// xfrm (child space chOff/chExt onto off/ext), as OOXML defines.
type decorGroup struct {
	Properties struct {
		Xfrm *decorGroupXfrm `xml:"xfrm"`
	} `xml:"grpSpPr"`
	decorTree
}

type decorGroupXfrm struct {
	Off   *offsetXML  `xml:"off"`
	Ext   *extentsXML `xml:"ext"`
	ChOff *offsetXML  `xml:"chOff"`
	ChExt *extentsXML `xml:"chExt"`
}

type decorPicture struct {
	NV struct {
		CNV struct {
			Name string `xml:"name,attr"`
		} `xml:"cNvPr"`
		NVP struct {
			PH *struct{} `xml:"ph"`
		} `xml:"nvPr"`
	} `xml:"nvPicPr"`
	Properties struct {
		Xfrm *transformXML `xml:"xfrm"`
	} `xml:"spPr"`
}

type decorShape struct {
	NV struct {
		CNV struct {
			Name string `xml:"name,attr"`
		} `xml:"cNvPr"`
		NVP struct {
			PH *struct{} `xml:"ph"`
		} `xml:"nvPr"`
	} `xml:"nvSpPr"`
	Properties struct {
		Xfrm *struct {
			Off *struct {
				X int64 `xml:"x,attr"`
				Y int64 `xml:"y,attr"`
			} `xml:"off"`
			Ext *struct {
				CX int64 `xml:"cx,attr"`
				CY int64 `xml:"cy,attr"`
			} `xml:"ext"`
		} `xml:"xfrm"`
		Solid *struct {
			SRGB   *decorColor `xml:"srgbClr"`
			Scheme *decorColor `xml:"schemeClr"`
		} `xml:"solidFill"`
		Gradient *struct {
			Stops []struct {
				SRGB   *decorColor `xml:"srgbClr"`
				Scheme *decorColor `xml:"schemeClr"`
			} `xml:"gsLst>gs"`
		} `xml:"gradFill"`
		Blip *struct{} `xml:"blipFill"`
		Patt *struct{} `xml:"pattFill"`
		Geom *struct {
			Prst string `xml:"prst,attr"`
		} `xml:"prstGeom"`
	} `xml:"spPr"`
}

type decorColor struct {
	Alpha *struct {
		Val int `xml:"val,attr"`
	} `xml:"alpha"`
}

func parseDecorRegions(data []byte, source string) ([]types.DecorRegion, error) {
	var doc decorDocument
	if err := xml.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("parse %s decorative shapes: %w", source, err)
	}
	regions := make([]types.DecorRegion, 0, len(doc.Shapes))
	collectDecorRegions(decorTree(doc), nil, source, false, &regions)
	return regions, nil
}

// ruleMaxThickness is the thickest a line's bounding box may be (3pt, EMU) to
// read as a rule: a longer or diagonal stroke is artwork, not a separator.
const ruleMaxThickness int64 = 38100

// ruleMinThickness is the thickness a zero-width rule box is given, so the
// region has an area.
const ruleMinThickness int64 = 12700

// parseRuleRegions returns the straight lines of a layout or master (connectors
// and line-geometry shapes) that read as rules, each as a thin region. They are
// not decor regions: a rule is not an opaque panel the content frame keeps
// clear of, so they feed only the checks that ask whether something drawn
// crosses them (a takeaway band over a column rule).
func parseRuleRegions(data []byte, source string) ([]types.DecorRegion, error) {
	var doc decorDocument
	if err := xml.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("parse %s rules: %w", source, err)
	}
	var regions []types.DecorRegion
	collectRuleRegions(decorTree(doc), nil, source, &regions)
	return regions, nil
}

func collectRuleRegions(tree decorTree, parents []*decorGroupXfrm, source string, regions *[]types.DecorRegion) {
	add := func(name string, x, y, cx, cy int64) {
		for i := len(parents) - 1; i >= 0; i-- {
			x, y, cx, cy = mapDecorGroupBox(x, y, cx, cy, parents[i])
		}
		if cx < 0 || cy < 0 || min(cx, cy) > ruleMaxThickness || max(cx, cy) == 0 {
			return
		}
		cx, cy = max(cx, ruleMinThickness), max(cy, ruleMinThickness)
		*regions = append(*regions, types.DecorRegion{Source: source, Name: name, X: x, Y: y, Width: cx, Height: cy})
	}
	for _, c := range tree.Connectors {
		if x := c.Properties.Xfrm; x != nil && x.Offset != nil && x.Extents != nil {
			add("rule", x.Offset.X, x.Offset.Y, x.Extents.CX, x.Extents.CY)
		}
	}
	for _, shape := range tree.Shapes {
		p := shape.Properties
		if shape.NV.NVP.PH != nil || p.Geom == nil || p.Geom.Prst != "line" || p.Xfrm == nil || p.Xfrm.Off == nil || p.Xfrm.Ext == nil {
			continue
		}
		add(shape.NV.CNV.Name, p.Xfrm.Off.X, p.Xfrm.Off.Y, p.Xfrm.Ext.CX, p.Xfrm.Ext.CY)
	}
	for _, group := range tree.Groups {
		chain := append(append([]*decorGroupXfrm(nil), parents...), group.Properties.Xfrm)
		collectRuleRegions(group.decorTree, chain, source, regions)
	}
}

// parseArtRegions returns the pictures and the shapes filled with a picture (a
// cut-out figure, a brush stroke): the artwork a busy-background reading
// counts. The content frame reserves only part of it (decor regions).
func parseArtRegions(data []byte, source string) ([]types.DecorRegion, error) {
	var doc decorDocument
	if err := xml.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("parse %s artwork: %w", source, err)
	}
	var regions []types.DecorRegion
	collectDecorRegions(decorTree(doc), nil, source, true, &regions)
	return regions, nil
}

// collectDecorRegions walks a shape tree and its groups, mapping each child
// through the group transforms above it (innermost first).
func collectDecorRegions(tree decorTree, parents []*decorGroupXfrm, source string, artOnly bool, regions *[]types.DecorRegion) {
	add := func(name string, x, y, cx, cy int64) {
		for i := len(parents) - 1; i >= 0; i-- {
			x, y, cx, cy = mapDecorGroupBox(x, y, cx, cy, parents[i])
		}
		if cx > 0 && cy > 0 {
			*regions = append(*regions, types.DecorRegion{Source: source, Name: name, X: x, Y: y, Width: cx, Height: cy})
		}
	}
	for _, shape := range tree.Shapes {
		p := shape.Properties
		if !decorShapeCounts(shape, artOnly) {
			continue
		}
		add(shape.NV.CNV.Name, p.Xfrm.Off.X, p.Xfrm.Off.Y, p.Xfrm.Ext.CX, p.Xfrm.Ext.CY)
	}
	for _, picture := range tree.Pictures {
		xfrm := picture.Properties.Xfrm
		if picture.NV.NVP.PH != nil || xfrm == nil || xfrm.Offset == nil || xfrm.Extents == nil {
			continue
		}
		add(picture.NV.CNV.Name, xfrm.Offset.X, xfrm.Offset.Y, xfrm.Extents.CX, xfrm.Extents.CY)
	}
	for _, group := range tree.Groups {
		chain := append(append([]*decorGroupXfrm(nil), parents...), group.Properties.Xfrm)
		collectDecorRegions(group.decorTree, chain, source, artOnly, regions)
	}
}

// decorShapeCounts reports whether a shape is read as a decor (or, artOnly, art)
// region: a placed, non-placeholder shape with a fill the reading wants and no
// translucent solid fill.
func decorShapeCounts(shape decorShape, artOnly bool) bool {
	p := shape.Properties
	if shape.NV.NVP.PH != nil || (artOnly && p.Blip == nil) || (!artOnly && p.Solid == nil && p.Gradient == nil && p.Patt == nil) || p.Xfrm == nil || p.Xfrm.Off == nil || p.Xfrm.Ext == nil {
		return false
	}
	if p.Gradient != nil && gradientIsGlow(p.Gradient.Stops) {
		return false
	}
	if p.Solid != nil {
		if p.Solid.SRGB != nil && p.Solid.SRGB.Alpha != nil && p.Solid.SRGB.Alpha.Val < 100000 {
			return false
		}
		if p.Solid.Scheme != nil && p.Solid.Scheme.Alpha != nil && p.Solid.Scheme.Alpha.Val < 100000 {
			return false
		}
	}
	return true
}

// glowMaxAlpha is the opacity (percent of 100000) at or under which every stop
// of a gradient makes it a glow, not a panel: the soft radial highlights some
// masters scatter over the page at 6 to 14% are not art content keeps clear of
// (go-slide-creator-xa1a7).
const glowMaxAlpha = 40000

// gradientIsGlow reports a gradient whose stops all carry an alpha at or under
// glowMaxAlpha. A stop without an alpha is opaque.
func gradientIsGlow(stops []struct {
	SRGB   *decorColor `xml:"srgbClr"`
	Scheme *decorColor `xml:"schemeClr"`
}) bool {
	if len(stops) == 0 {
		return false
	}
	for _, st := range stops {
		c := st.SRGB
		if c == nil {
			c = st.Scheme
		}
		if c == nil || c.Alpha == nil || c.Alpha.Val > glowMaxAlpha {
			return false
		}
	}
	return true
}

// mapDecorGroupBox maps a child box out of one group's child space. A group
// without a usable transform leaves the box as is (PowerPoint's identity
// default).
func mapDecorGroupBox(x, y, cx, cy int64, g *decorGroupXfrm) (int64, int64, int64, int64) {
	if g == nil || g.Off == nil || g.Ext == nil || g.ChOff == nil || g.ChExt == nil || g.ChExt.CX <= 0 || g.ChExt.CY <= 0 {
		return x, y, cx, cy
	}
	return g.Off.X + (x-g.ChOff.X)*g.Ext.CX/g.ChExt.CX,
		g.Off.Y + (y-g.ChOff.Y)*g.Ext.CY/g.ChExt.CY,
		cx * g.Ext.CX / g.ChExt.CX,
		cy * g.Ext.CY / g.ChExt.CY
}

// parseShapeRegions returns the box of every placed, non-placeholder shape and
// picture in the part, whatever its fill or geometry, groups mapped to the slide.
func parseShapeRegions(data []byte, source string) ([]types.DecorRegion, error) {
	var doc decorDocument
	if err := xml.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("parse %s shapes: %w", source, err)
	}
	var regions []types.DecorRegion
	collectShapeRegions(decorTree(doc), nil, source, &regions)
	return regions, nil
}

func collectShapeRegions(tree decorTree, parents []*decorGroupXfrm, source string, regions *[]types.DecorRegion) {
	add := func(name string, x, y, cx, cy int64) {
		for i := len(parents) - 1; i >= 0; i-- {
			x, y, cx, cy = mapDecorGroupBox(x, y, cx, cy, parents[i])
		}
		if cx > 0 && cy > 0 {
			*regions = append(*regions, types.DecorRegion{Source: source, Name: name, X: x, Y: y, Width: cx, Height: cy})
		}
	}
	for _, shape := range tree.Shapes {
		p := shape.Properties
		if shape.NV.NVP.PH != nil || p.Xfrm == nil || p.Xfrm.Off == nil || p.Xfrm.Ext == nil {
			continue
		}
		add(shape.NV.CNV.Name, p.Xfrm.Off.X, p.Xfrm.Off.Y, p.Xfrm.Ext.CX, p.Xfrm.Ext.CY)
	}
	for _, picture := range tree.Pictures {
		if x := picture.Properties.Xfrm; picture.NV.NVP.PH == nil && x != nil && x.Offset != nil && x.Extents != nil {
			add(picture.NV.CNV.Name, x.Offset.X, x.Offset.Y, x.Extents.CX, x.Extents.CY)
		}
	}
	for _, group := range tree.Groups {
		chain := append(append([]*decorGroupXfrm(nil), parents...), group.Properties.Xfrm)
		collectShapeRegions(group.decorTree, chain, source, regions)
	}
}
