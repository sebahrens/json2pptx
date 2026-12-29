package pptx

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Native chart parts: a real DrawingML chart (ppt/charts/chartN.xml) instead
// of a picture, so the recipient can edit the numbers in PowerPoint
// (go-slide-creator-x6csu). The writer covers the simplest, most common chart
// types: clustered column, line and pie. Every colour is a theme scheme
// reference (accent1..accent6, tx1, bg1) and every font is the theme's minor
// font ("+mn-lt"), so the chart follows the template like the rest of the deck.

// Chart part constants.
const (
	// ContentTypeChart is the content type of a ppt/charts/chartN.xml part.
	ContentTypeChart = "application/vnd.openxmlformats-officedocument.drawingml.chart+xml"
	// ContentTypeWorkbook is the content type of an embedded .xlsx workbook.
	ContentTypeWorkbook = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
	// RelTypeChart is the slide -> chart relationship type.
	RelTypeChart = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/chart"
	// RelTypePackage is the chart -> embedded workbook relationship type.
	RelTypePackage = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/package"

	nsChart = "http://schemas.openxmlformats.org/drawingml/2006/chart"
	nsDML   = "http://schemas.openxmlformats.org/drawingml/2006/main"
	nsRel   = "http://schemas.openxmlformats.org/officeDocument/2006/relationships"

	// NativeChartMaxSeries bounds the series count (workbook columns B..Z).
	NativeChartMaxSeries = 25
)

// NativeChartType names a chart type the native writer can express.
type NativeChartType string

// The chart types the native writer supports.
const (
	NativeChartColumn NativeChartType = "column"
	NativeChartLine   NativeChartType = "line"
	NativeChartPie    NativeChartType = "pie"
)

// NativeChartSeries is one data series.
type NativeChartSeries struct {
	Name   string
	Values []float64
}

// NativeChart describes one native chart. The zero value is not valid: set
// Type, Categories and at least one Series.
type NativeChart struct {
	Type       NativeChartType
	Title      string
	Subtitle   string
	Categories []string
	Series     []NativeChartSeries

	// ShowValues draws a data label on every point.
	ShowValues bool
	// Highlight lists the 0-based categories a single-series column chart
	// paints in accent1 (the rest turn neutral) when HighlightSet is true.
	Highlight    []int
	HighlightSet bool
	// YMin / YMax bound the value axis when non-nil.
	YMin, YMax *float64

	// Accent is the colour element of a single-series column or line chart,
	// its highlighted bars included: the template's primary fill. Empty keeps
	// accent1; a dark page takes Dark.Palette.
	Accent string

	// Dark, when set, draws the chart for a dark page: text, axes and gridlines
	// in the theme's light ink instead of tx1 (which a layout that paints a dark
	// background under a light colour map resolves to the page colour), and the
	// series in Dark.Palette (go-slide-creator-sr2u7).
	Dark *NativeChartDark
}

// NativeChartDark is the dark-page look of a native chart.
type NativeChartDark struct {
	// Palette holds one colour element per series (cycled; per slice for a pie),
	// for example `<a:schemeClr val="accent2"/>`. Empty keeps the accents.
	Palette []string
	// PageHex is the page colour ("RRGGBB"), the outline of a pie slice.
	PageHex string
}

// ink is the scheme colour of chart text and rules: tx1 at lumMod/lumOff on a
// light page, the light ink lt1 at lumMod on a dark one.
func (c *NativeChart) ink(lumMod, lumOff int) string {
	if c.Dark != nil {
		return `<a:schemeClr val="lt1"><a:lumMod val="` + strconv.Itoa(lumMod) + `"/></a:schemeClr>`
	}
	return `<a:schemeClr val="tx1"><a:lumMod val="` + strconv.Itoa(lumMod) + `"/><a:lumOff val="` + strconv.Itoa(lumOff) + `"/></a:schemeClr>`
}

func (c *NativeChart) textClr() string {
	if c.Dark != nil {
		return c.ink(90000, 0)
	}
	return c.ink(65000, 35000)
}

// fill is the colour of series (or slice) i.
func (c *NativeChart) fill(i int) string {
	if c.Dark != nil && len(c.Dark.Palette) > 0 {
		return c.Dark.Palette[i%len(c.Dark.Palette)]
	}
	if c.Accent != "" && len(c.Series) == 1 && c.Type != NativeChartPie {
		return c.Accent
	}
	return schemeFill(i)
}

func (c *NativeChart) neutral() string {
	if c.Dark != nil {
		return `<a:schemeClr val="lt1"><a:lumMod val="65000"/></a:schemeClr>`
	}
	return neutralFill
}

func (c *NativeChart) sliceOutline() string {
	if c.Dark != nil && c.Dark.PageHex != "" {
		return `<a:srgbClr val="` + c.Dark.PageHex + `"/>`
	}
	return `<a:schemeClr val="bg1"/>`
}

func (c *NativeChart) axisInk() string {
	if c.Dark != nil {
		return c.ink(55000, 0)
	}
	return c.ink(25000, 75000)
}

func (c *NativeChart) gridInk() string {
	if c.Dark != nil {
		return c.ink(35000, 0)
	}
	return c.ink(15000, 85000)
}

// Validate reports why the chart cannot be written.
func (c *NativeChart) Validate() error {
	switch c.Type {
	case NativeChartColumn, NativeChartLine, NativeChartPie:
	default:
		return fmt.Errorf("unsupported native chart type %q", c.Type)
	}
	if len(c.Categories) == 0 {
		return errors.New("native chart has no categories")
	}
	if len(c.Series) == 0 || len(c.Series) > NativeChartMaxSeries {
		return fmt.Errorf("native chart needs 1..%d series, got %d", NativeChartMaxSeries, len(c.Series))
	}
	if c.Type == NativeChartPie && len(c.Series) != 1 {
		return errors.New("native pie chart takes exactly one series")
	}
	for _, s := range c.Series {
		if len(s.Values) != len(c.Categories) {
			return fmt.Errorf("series %q has %d values for %d categories", s.Name, len(s.Values), len(c.Categories))
		}
		for _, v := range s.Values {
			if math.IsNaN(v) || math.IsInf(v, 0) {
				return fmt.Errorf("series %q has a non-finite value", s.Name)
			}
		}
	}
	return nil
}

func xmlText(s string) string {
	var b bytes.Buffer
	for _, r := range s {
		if IsIllegalXMLChar(r) {
			continue
		}
		b.WriteRune(r)
	}
	var out bytes.Buffer
	_ = xml.EscapeText(&out, b.Bytes())
	return out.String()
}

func fmtNum(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

func seriesCol(i int) string { return string(rune('B' + i)) }

// schemeFill is the fill of series i: accent1..accent6, cycling with a darker
// shade past the sixth so more than six series stay distinguishable.
func schemeFill(i int) string {
	accent := fmt.Sprintf("accent%d", i%6+1)
	switch i / 6 {
	case 0:
		return `<a:schemeClr val="` + accent + `"/>`
	case 1:
		return `<a:schemeClr val="` + accent + `"><a:lumMod val="60000"/></a:schemeClr>`
	default:
		return `<a:schemeClr val="` + accent + `"><a:lumMod val="40000"/><a:lumOff val="60000"/></a:schemeClr>`
	}
}

const generalFmt = "General"

const neutralFill = `<a:schemeClr val="bg1"><a:lumMod val="75000"/></a:schemeClr>`

func (c *NativeChart) txPr() string {
	return `<c:txPr><a:bodyPr/><a:lstStyle/><a:p><a:pPr><a:defRPr sz="1200" b="0"><a:solidFill>` + c.textClr() + `</a:solidFill><a:latin typeface="+mn-lt"/></a:defRPr></a:pPr>` +
		`<a:endParaRPr lang="en-US"/></a:p></c:txPr>`
}

func (c *NativeChart) strRef(f string, vals []string) string {
	var b strings.Builder
	b.WriteString(`<c:strRef><c:f>` + f + `</c:f><c:strCache><c:ptCount val="` + strconv.Itoa(len(vals)) + `"/>`)
	for i, v := range vals {
		b.WriteString(`<c:pt idx="` + strconv.Itoa(i) + `"><c:v>` + xmlText(v) + `</c:v></c:pt>`)
	}
	b.WriteString(`</c:strCache></c:strRef>`)
	return b.String()
}

func (c *NativeChart) numRef(f string, vals []float64) string {
	var b strings.Builder
	b.WriteString(`<c:numRef><c:f>` + f + `</c:f><c:numCache><c:formatCode>General</c:formatCode><c:ptCount val="` + strconv.Itoa(len(vals)) + `"/>`)
	for i, v := range vals {
		b.WriteString(`<c:pt idx="` + strconv.Itoa(i) + `"><c:v>` + fmtNum(v) + `</c:v></c:pt>`)
	}
	b.WriteString(`</c:numCache></c:numRef>`)
	return b.String()
}

func (c *NativeChart) dLbls() string {
	if c.Type == NativeChartPie {
		if c.ShowValues {
			return `<c:dLbls><c:spPr><a:noFill/><a:ln><a:noFill/></a:ln></c:spPr>` + c.txPr() +
				`<c:dLblPos val="outEnd"/><c:showLegendKey val="0"/><c:showVal val="1"/><c:showCatName val="0"/><c:showSerName val="0"/><c:showPercent val="0"/><c:showBubbleSize val="0"/><c:showLeaderLines val="1"/></c:dLbls>`
		}
		return `<c:dLbls><c:spPr><a:noFill/><a:ln><a:noFill/></a:ln></c:spPr>` + c.txPr() +
			`<c:dLblPos val="outEnd"/><c:showLegendKey val="0"/><c:showVal val="0"/><c:showCatName val="0"/><c:showSerName val="0"/><c:showPercent val="1"/><c:showBubbleSize val="0"/><c:showLeaderLines val="1"/></c:dLbls>`
	}
	if !c.ShowValues {
		return ""
	}
	pos := "outEnd"
	if c.Type == NativeChartLine {
		pos = "t"
	}
	return `<c:dLbls><c:spPr><a:noFill/><a:ln><a:noFill/></a:ln></c:spPr>` + c.txPr() +
		`<c:dLblPos val="` + pos + `"/><c:showLegendKey val="0"/><c:showVal val="1"/><c:showCatName val="0"/><c:showSerName val="0"/><c:showPercent val="0"/><c:showBubbleSize val="0"/></c:dLbls>`
}

func (c *NativeChart) highlighted() map[int]bool {
	if !c.HighlightSet || c.Type != NativeChartColumn || len(c.Series) != 1 {
		return nil
	}
	m := make(map[int]bool, len(c.Highlight))
	for _, i := range c.Highlight {
		m[i] = true
	}
	return m
}

func (c *NativeChart) ser(i int) string {
	s := c.Series[i]
	n := len(c.Categories)
	var b strings.Builder
	b.WriteString(`<c:ser><c:idx val="` + strconv.Itoa(i) + `"/><c:order val="` + strconv.Itoa(i) + `"/>`)
	b.WriteString(`<c:tx>` + c.strRef("Sheet1!$"+seriesCol(i)+"$1", []string{s.Name}) + `</c:tx>`)
	switch c.Type {
	case NativeChartColumn:
		hl := c.highlighted()
		fill := c.fill(i)
		if hl != nil {
			fill = c.neutral()
		}
		b.WriteString(`<c:spPr><a:solidFill>` + fill + `</a:solidFill></c:spPr><c:invertIfNegative val="0"/>`)
		if hl != nil {
			for k := 0; k < n; k++ {
				if hl[k] {
					b.WriteString(`<c:dPt><c:idx val="` + strconv.Itoa(k) + `"/><c:invertIfNegative val="0"/><c:bubble3D val="0"/><c:spPr><a:solidFill>` +
						c.fill(0) + `</a:solidFill></c:spPr></c:dPt>`)
				}
			}
		}
	case NativeChartLine:
		b.WriteString(`<c:spPr><a:ln w="28575" cap="rnd"><a:solidFill>` + c.fill(i) + `</a:solidFill><a:round/></a:ln></c:spPr>` +
			`<c:marker><c:symbol val="circle"/><c:size val="7"/><c:spPr><a:solidFill>` + c.fill(i) + `</a:solidFill><a:ln w="9525"><a:solidFill>` + c.fill(i) + `</a:solidFill></a:ln></c:spPr></c:marker>`)
	case NativeChartPie:
		for k := 0; k < n; k++ {
			b.WriteString(`<c:dPt><c:idx val="` + strconv.Itoa(k) + `"/><c:bubble3D val="0"/><c:spPr><a:solidFill>` + c.fill(k) +
				`</a:solidFill><a:ln w="19050"><a:solidFill>` + c.sliceOutline() + `</a:solidFill></a:ln></c:spPr></c:dPt>`)
		}
	}
	b.WriteString(c.dLbls())
	last := strconv.Itoa(n + 1)
	b.WriteString(`<c:cat>` + c.strRef("Sheet1!$A$2:$A$"+last, c.Categories) + `</c:cat>`)
	b.WriteString(`<c:val>` + c.numRef("Sheet1!$"+seriesCol(i)+"$2:$"+seriesCol(i)+"$"+last, s.Values) + `</c:val>`)
	if c.Type == NativeChartLine {
		b.WriteString(`<c:smooth val="0"/>`)
	}
	b.WriteString(`</c:ser>`)
	return b.String()
}

func (c *NativeChart) titleXML() string {
	if c.Title == "" {
		return `<c:autoTitleDeleted val="1"/>`
	}
	run := func(text string, sz int, bold bool) string {
		b := "0"
		if bold {
			b = "1"
		}
		return `<a:p><a:pPr><a:defRPr sz="` + strconv.Itoa(sz) + `" b="` + b + `"/></a:pPr><a:r><a:rPr lang="en-US" sz="` + strconv.Itoa(sz) + `" b="` + b +
			`"><a:solidFill>` + c.textClr() + `</a:solidFill><a:latin typeface="+mn-lt"/></a:rPr><a:t>` + xmlText(text) + `</a:t></a:r></a:p>`
	}
	paras := run(c.Title, 1400, true)
	if c.Subtitle != "" {
		paras += run(c.Subtitle, 1200, false)
	}
	return `<c:title><c:tx><c:rich><a:bodyPr/><a:lstStyle/>` + paras + `</c:rich></c:tx><c:overlay val="0"/></c:title><c:autoTitleDeleted val="0"/>`
}

const (
	catAxID = "111111111"
	valAxID = "222222222"
)

func (c *NativeChart) axes() string {
	axLine := `<c:spPr><a:ln w="9525"><a:solidFill>` + c.axisInk() + `</a:solidFill></a:ln></c:spPr>`
	scaling := `<c:scaling><c:orientation val="minMax"/>`
	if c.YMax != nil {
		scaling += `<c:max val="` + fmtNum(*c.YMax) + `"/>`
	}
	if c.YMin != nil {
		scaling += `<c:min val="` + fmtNum(*c.YMin) + `"/>`
	}
	scaling += `</c:scaling>`
	return `<c:catAx><c:axId val="` + catAxID + `"/><c:scaling><c:orientation val="minMax"/></c:scaling><c:delete val="0"/><c:axPos val="b"/>` +
		`<c:numFmt formatCode="` + generalFmt + `" sourceLinked="1"/><c:majorTickMark val="none"/><c:minorTickMark val="none"/><c:tickLblPos val="nextTo"/>` +
		axLine + c.txPr() +
		`<c:crossAx val="` + valAxID + `"/><c:crosses val="autoZero"/><c:auto val="1"/><c:lblAlgn val="ctr"/><c:lblOffset val="100"/><c:noMultiLvlLbl val="0"/></c:catAx>` +
		`<c:valAx><c:axId val="` + valAxID + `"/>` + scaling + `<c:delete val="0"/><c:axPos val="l"/>` +
		`<c:majorGridlines><c:spPr><a:ln w="9525"><a:solidFill>` + c.gridInk() + `</a:solidFill></a:ln></c:spPr></c:majorGridlines>` +
		`<c:numFmt formatCode="` + generalFmt + `" sourceLinked="1"/><c:majorTickMark val="none"/><c:minorTickMark val="none"/><c:tickLblPos val="nextTo"/>` +
		`<c:spPr><a:ln><a:noFill/></a:ln></c:spPr>` + c.txPr() +
		`<c:crossAx val="` + catAxID + `"/><c:crosses val="autoZero"/><c:crossBetween val="between"/></c:valAx>`
}

// PartXML returns the chart part (ppt/charts/chartN.xml). The part references
// its embedded workbook as relationship rId1 (see PartRelsXML).
func (c *NativeChart) PartXML() ([]byte, error) {
	if err := c.Validate(); err != nil {
		return nil, err
	}
	var plot strings.Builder
	plot.WriteString(`<c:plotArea><c:layout/>`)
	switch c.Type {
	case NativeChartColumn:
		plot.WriteString(`<c:barChart><c:barDir val="col"/><c:grouping val="clustered"/><c:varyColors val="0"/>`)
		for i := range c.Series {
			plot.WriteString(c.ser(i))
		}
		plot.WriteString(`<c:gapWidth val="80"/><c:axId val="` + catAxID + `"/><c:axId val="` + valAxID + `"/></c:barChart>`)
		plot.WriteString(c.axes())
	case NativeChartLine:
		plot.WriteString(`<c:lineChart><c:grouping val="standard"/><c:varyColors val="0"/>`)
		for i := range c.Series {
			plot.WriteString(c.ser(i))
		}
		plot.WriteString(`<c:marker val="1"/><c:axId val="` + catAxID + `"/><c:axId val="` + valAxID + `"/></c:lineChart>`)
		plot.WriteString(c.axes())
	case NativeChartPie:
		plot.WriteString(`<c:pieChart><c:varyColors val="1"/>` + c.ser(0) + `<c:firstSliceAng val="0"/></c:pieChart>`)
	}
	plot.WriteString(`<c:spPr><a:noFill/><a:ln><a:noFill/></a:ln></c:spPr></c:plotArea>`)

	legend := ""
	if len(c.Series) > 1 {
		legend = `<c:legend><c:legendPos val="b"/><c:overlay val="0"/>` + c.txPr() + `</c:legend>`
	} else if c.Type == NativeChartPie {
		legend = `<c:legend><c:legendPos val="r"/><c:overlay val="0"/>` + c.txPr() + `</c:legend>`
	}

	var b strings.Builder
	b.WriteString(xml.Header)
	b.WriteString(`<c:chartSpace xmlns:c="` + nsChart + `" xmlns:a="` + nsDML + `" xmlns:r="` + nsRel + `">`)
	b.WriteString(`<c:date1904 val="0"/><c:roundedCorners val="0"/>`)
	b.WriteString(`<c:chart>` + c.titleXML() + plot.String() + legend + `<c:plotVisOnly val="1"/><c:dispBlanksAs val="gap"/></c:chart>`)
	b.WriteString(`<c:spPr><a:noFill/><a:ln><a:noFill/></a:ln></c:spPr>`)
	b.WriteString(c.txPr())
	b.WriteString(`<c:externalData r:id="rId1"><c:autoUpdate val="0"/></c:externalData>`)
	b.WriteString(`</c:chartSpace>`)
	return []byte(b.String()), nil
}

// PartRelsXML returns the chart part's relationships: rId1 is the embedded
// workbook at workbookTarget (relative to ppt/charts/, e.g.
// "../embeddings/Microsoft_Excel_Sheet1.xlsx").
func PartRelsXML(workbookTarget string) []byte {
	return []byte(xml.Header + `<Relationships xmlns="` + NsPackageRels + `"><Relationship Id="rId1" Type="` + RelTypePackage +
		`" Target="` + xmlText(workbookTarget) + `"/></Relationships>`)
}

// ChartFrameOptions positions a chart graphicFrame on a slide.
type ChartFrameOptions struct {
	ID                 uint32
	Name               string
	Description        string
	RelID              string
	OffsetX, OffsetY   int64
	ExtentCX, ExtentCY int64
}

// GenerateChartFrame returns the p:graphicFrame that shows a chart part. The
// c and r namespaces are declared on the c:chart element, so the fragment can
// be inserted into any slide spTree.
func GenerateChartFrame(o ChartFrameOptions) []byte {
	name := o.Name
	if name == "" {
		name = "Chart " + strconv.FormatUint(uint64(o.ID), 10)
	}
	return []byte(`<p:graphicFrame><p:nvGraphicFramePr><p:cNvPr id="` + strconv.FormatUint(uint64(o.ID), 10) + `" name="` + xmlText(name) +
		`" descr="` + xmlText(o.Description) + `"/><p:cNvGraphicFramePr><a:graphicFrameLocks noGrp="1"/></p:cNvGraphicFramePr><p:nvPr/></p:nvGraphicFramePr>` +
		`<p:xfrm><a:off x="` + strconv.FormatInt(o.OffsetX, 10) + `" y="` + strconv.FormatInt(o.OffsetY, 10) +
		`"/><a:ext cx="` + strconv.FormatInt(o.ExtentCX, 10) + `" cy="` + strconv.FormatInt(o.ExtentCY, 10) + `"/></p:xfrm>` +
		`<a:graphic><a:graphicData uri="` + nsChart + `"><c:chart xmlns:c="` + nsChart + `" xmlns:r="` + nsRel + `" r:id="` + o.RelID + `"/></a:graphicData></a:graphic></p:graphicFrame>`)
}
