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
