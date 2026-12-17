package render

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"strings"

	"github.com/sebahrens/json2pptx/internal/utils"
)

// ChartExhibit describes the PowerPoint representation on a physical slide.
type ChartExhibit struct {
	SlideIndex int    `json:"slide_index"`
	Format     string `json:"format"`
	EditData   bool   `json:"edit_data"`
}

const (
	drawingML      = "http://schemas.openxmlformats.org/drawingml/2006/main"
	chartML        = "http://schemas.openxmlformats.org/drawingml/2006/chart"
	presentationML = "http://schemas.openxmlformats.org/presentationml/2006/main"
	officeRels     = "http://schemas.openxmlformats.org/officeDocument/2006/relationships"
)

// ChartExhibits inspects the artifact in presentation order. chartSlides
// identifies pages where a composed exhibit or generated picture can stand
// in for a chart. Native charts are detected on every page.
func ChartExhibits(filename string, chartSlides map[int]bool) ([]ChartExhibit, error) {
	z, err := zip.OpenReader(filename)
	if err != nil {
		return nil, err
	}
	defer func() { _ = z.Close() }()
	p := &pptxParts{files: make(map[string]*zip.File, len(z.File))}
	for _, f := range z.File {
		p.files[f.Name] = f
	}

	const pres = "ppt/presentation.xml"
	data, err := p.read(pres)
	if err != nil {
		return nil, err
	}
	var ids struct {
		Slides []struct {
			ID string `xml:"http://schemas.openxmlformats.org/officeDocument/2006/relationships id,attr"`
		} `xml:"sldIdLst>sldId"`
	}
	if err := xml.Unmarshal(data, &ids); err != nil {
		return nil, fmt.Errorf("parse presentation slides: %w", err)
	}
	rels, err := p.relationships(pres)
	if err != nil {
		return nil, err
	}
	var exhibits []ChartExhibit
	for i, id := range ids.Slides {
		part := relationshipPart(pres, id.ID, officeRels+"/slide", rels)
		rows, err := p.slideChartExhibits(part, i, chartSlides[i])
		if err != nil {
			return nil, err
		}
		exhibits = append(exhibits, rows...)
	}
	return exhibits, nil
}

func relationshipPart(part, id, typ string, rels []partRelationship) string {
	for _, rel := range rels {
		if rel.ID == id && utils.NormalizeRelType(rel.Type) == typ && !strings.EqualFold(rel.TargetMode, "External") {
			return resolvePartTarget(part, rel.Target)
		}
	}
	return ""
}

func (p *pptxParts) slideChartExhibits(part string, index int, chartSlide bool) ([]ChartExhibit, error) {
	data, err := p.read(part)
	if err != nil {
		return nil, err
	}
	rels, err := p.relationships(part)
	if err != nil {
		return nil, err
	}
	var exhibits []ChartExhibit
	hasShapes := false
	d := xml.NewDecoder(bytes.NewReader(data))
	for {
		token, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("parse slide %d chart exhibits: %w", index, err)
		}
		start, ok := token.(xml.StartElement)
		if !ok {
			continue
		}
		switch start.Name {
		case xml.Name{Space: chartML, Local: "chart"}:
			if row, ok := p.nativeExhibit(part, index, start, rels); ok {
				exhibits = append(exhibits, row)
			}
		case xml.Name{Space: presentationML, Local: "pic"}:
			if !chartSlide {
				continue
			}
			var pic struct {
				Blip struct {
					PNG string `xml:"http://schemas.openxmlformats.org/officeDocument/2006/relationships embed,attr"`
					SVG struct {
						ID string `xml:"http://schemas.openxmlformats.org/officeDocument/2006/relationships embed,attr"`
					} `xml:"extLst>ext>svgBlip"`
				} `xml:"blipFill>blip"`
			}
			if err := d.DecodeElement(&pic, &start); err != nil {
				return nil, fmt.Errorf("parse slide %d picture: %w", index, err)
			}
			if p.exhibitImage(part, pic.Blip.SVG.ID, rels) || p.exhibitImage(part, pic.Blip.PNG, rels) {
				exhibits = append(exhibits, ChartExhibit{SlideIndex: index, Format: "picture"})
			}
		case xml.Name{Space: drawingML, Local: "prstGeom"}, xml.Name{Space: drawingML, Local: "custGeom"}:
			hasShapes = true
		}
	}
	if chartSlide && len(exhibits) == 0 {
		format := "unknown"
		if hasShapes {
			format = "composed_shapes"
		}
		exhibits = append(exhibits, ChartExhibit{SlideIndex: index, Format: format})
	}
	return exhibits, nil
}

func (p *pptxParts) exhibitImage(part, id string, rels []partRelationship) bool {
	target := relationshipPart(part, id, officeRels+"/image", rels)
	return p.files[target] != nil
}

func (p *pptxParts) chartHasWorkbook(part string, data []byte) bool {
	var chart struct {
		ExternalData struct {
			ID string `xml:"http://schemas.openxmlformats.org/officeDocument/2006/relationships id,attr"`
		} `xml:"http://schemas.openxmlformats.org/drawingml/2006/chart externalData"`
	}
	if xml.Unmarshal(data, &chart) != nil || chart.ExternalData.ID == "" {
		return false
	}
	rels, err := p.relationships(part)
	if err != nil {
		return false
	}
	workbook, err := p.read(relationshipPart(part, chart.ExternalData.ID, officeRels+"/package", rels))
	if err != nil {
		return false
	}
	z, err := zip.NewReader(bytes.NewReader(workbook), int64(len(workbook)))
	if err != nil {
		return false
	}
	for _, file := range z.File {
		if file.Name == "xl/workbook.xml" {
			return true
		}
	}
	return false
}

func (p *pptxParts) nativeExhibit(part string, index int, start xml.StartElement, rels []partRelationship) (ChartExhibit, bool) {
	for _, attr := range start.Attr {
		if attr.Name != (xml.Name{Space: officeRels, Local: "id"}) {
			continue
		}
		target := relationshipPart(part, attr.Value, officeRels+"/chart", rels)
		if chart, err := p.read(target); err == nil {
			return ChartExhibit{SlideIndex: index, Format: "native_chart", EditData: p.chartHasWorkbook(target, chart)}, true
		}
	}
	return ChartExhibit{}, false
}
