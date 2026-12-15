package template

import "testing"

func TestParseTableStyleHeaderReadsBodyInkAndFills(t *testing.T) {
	inner := `<a:wholeTbl><a:tcTxStyle><a:fontRef idx="minor"><a:prstClr val="black"/></a:fontRef><a:schemeClr val="dk1"/></a:tcTxStyle><a:tcStyle><a:tcBdr/><a:fill><a:solidFill><a:schemeClr val="accent1"><a:tint val="20000"/></a:schemeClr></a:solidFill></a:fill></a:tcStyle></a:wholeTbl>` +
		`<a:band1H><a:tcStyle><a:tcBdr/><a:fill><a:solidFill><a:schemeClr val="accent1"><a:tint val="40000"/></a:schemeClr></a:solidFill></a:fill></a:tcStyle></a:band1H>` +
		`<a:firstRow><a:tcTxStyle b="on"><a:fontRef idx="minor"><a:prstClr val="black"/></a:fontRef><a:schemeClr val="lt1"/></a:tcTxStyle><a:tcStyle><a:fill><a:solidFill><a:schemeClr val="accent1"/></a:solidFill></a:fill></a:tcStyle></a:firstRow>`
	h := parseTableStyleHeader(inner)
	if h.BodyText != "dk1" || len(h.BodyFills) != 2 {
		t.Fatalf("body ink %q fills %v, want dk1 and two fills", h.BodyText, h.BodyFills)
	}
	if h.Text != "lt1" || h.Fill != "accent1" {
		t.Fatalf("header read as %q on %q", h.Text, h.Fill)
	}
}

// A design-tool export writes the style ink after a font element, not a
// fontRef, and may use literal colours: the header and body inks must still be
// read, or the contrast of the style's own colours is never checked
// (go-slide-creator-0t19l).
func TestParseTableStyleHeaderReadsDesignToolExport(t *testing.T) {
	inner := `<a:wholeTbl><a:tcTxStyle b="off" i="off"><a:font><a:latin typeface="Arial"/></a:font><a:schemeClr val="dk1"/></a:tcTxStyle><a:tcStyle><a:fill><a:solidFill><a:srgbClr val="FAEBE9"/></a:solidFill></a:fill></a:tcStyle></a:wholeTbl>` +
		`<a:firstRow><a:tcTxStyle b="on"><a:font><a:latin typeface="Arial"/></a:font><a:schemeClr val="lt1"/></a:tcTxStyle><a:tcStyle><a:fill><a:solidFill><a:srgbClr val="e47452"/></a:solidFill></a:fill></a:tcStyle></a:firstRow>`
	h := parseTableStyleHeader(inner)
	if h.Text != "lt1" || h.Fill != "#E47452" || h.BodyText != "dk1" {
		t.Fatalf("header %q on %q, body ink %q; want lt1 on #E47452, dk1", h.Text, h.Fill, h.BodyText)
	}
}
