package main

import (
	"archive/zip"
	"encoding/xml"
	"io"
	"regexp"
	"strings"
	"unicode/utf8"
)

// NativeShare says how much of a generated deck sits in the template's own
// placeholders and how much is drawn as free shapes (go-slide-creator-x6csu):
// the share a person opening the file can edit as a document.
type NativeShare struct {
	// Slides is the deck's slide count; PlaceholderSlides the number whose
	// content sits in placeholders (a title-only cover or divider counts).
	Slides            int `json:"slides"`
	PlaceholderSlides int `json:"placeholder_slides"`
	// TextInPlaceholdersPct is the share of the deck's body text (titles and
	// footers aside) that sits in placeholders, 0-100.
	TextInPlaceholdersPct int `json:"text_in_placeholders_pct"`
}

// drawnPictureWeight is what a free picture or graphic frame counts for, in
// characters, when judging whether a slide's content is drawn: a chart drawn
// as a picture is content though it carries no text.
const drawnPictureWeight = 150

var slideEntry = regexp.MustCompile(`^ppt/slides/slide\d+\.xml$`)

// measureNativeShare reads a generated PPTX and measures its slides. It
// returns nil when the file cannot be read.
func measureNativeShare(pptxPath string) *NativeShare {
	zr, err := zip.OpenReader(pptxPath)
	if err != nil {
		return nil
	}
	defer zr.Close()
	out := &NativeShare{}
	var inPh, drawn int
	for _, f := range zr.File {
		if !slideEntry.MatchString(f.Name) {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			continue
		}
		data, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil {
			continue
		}
		body, free, pics := slideTextShare(data)
		out.Slides++
		inPh += body
		drawn += free
		if free+pics*drawnPictureWeight <= body {
			out.PlaceholderSlides++
		}
	}
	if out.Slides == 0 {
		return nil
	}
	if total := inPh + drawn; total > 0 {
		out.TextInPlaceholdersPct = (inPh*100 + total/2) / total
	}
	return out
}

// slideTextShare counts, for one slide, the body text in placeholders, the
// text in free shapes and the free pictures and frames. Titles, subtitles and
// footers are not counted: every layout carries them.
func slideTextShare(data []byte) (inPlaceholder, drawn, freePictures int) {
	dec := xml.NewDecoder(strings.NewReader(string(data)))
	depth := 0
	var (
		top      string // name of the spTree child being read
		topDepth int
		isPh     bool
		isSkipPh bool
		chars    int
		inText   bool
	)
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			depth++
			name := t.Name.Local
			if top == "" && depth == 4 && (name == "sp" || name == "pic" || name == "graphicFrame" || name == "grpSp" || name == "cxnSp") {
				top, topDepth, isPh, isSkipPh, chars = name, depth, false, false, 0
			}
			if top != "" && name == "ph" && !isPh {
				isPh = true
				isSkipPh = isChromePlaceholderType(attr(t, "type"))
			}
			inText = name == "t"
		case xml.EndElement:
			if top != "" && depth == topDepth {
				switch {
				case isSkipPh:
				case isPh:
					inPlaceholder += chars
				default:
					drawn += chars
					if top == "pic" || top == "graphicFrame" {
						freePictures++
					}
				}
				top = ""
			}
			depth--
			inText = false
		case xml.CharData:
			if top != "" && inText {
				chars += utf8.RuneCount([]byte(strings.TrimSpace(string(t))))
			}
		}
	}
	return inPlaceholder, drawn, freePictures
}

// isChromePlaceholderType reports the placeholder types every layout carries,
// which the text share does not count.
func isChromePlaceholderType(typ string) bool {
	switch typ {
	case "title", "ctrTitle", "subTitle", "ftr", "dt", "sldNum", "hdr":
		return true
	}
	return false
}

func attr(t xml.StartElement, name string) string {
	for _, a := range t.Attr {
		if a.Name.Local == name {
			return a.Value
		}
	}
	return ""
}
