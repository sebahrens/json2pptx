package render

import "testing"

func TestChartExhibitRelationshipPart(t *testing.T) {
	const strict = "http://purl.oclc.org/ooxml/officeDocument/relationships"
	for _, tc := range []struct {
		name, part, kind, actualType, mode, target, want string
	}{
		{"transitional chart", "ppt/slides/slide1.xml", "chart", officeRels + "/chart", "", "../charts/chart1.xml", "ppt/charts/chart1.xml"},
		{"strict workbook", "ppt/charts/chart1.xml", "package", strict + "/package", "", "../embeddings/book.xlsx", "ppt/embeddings/book.xlsx"},
		{"external workbook", "ppt/charts/chart1.xml", "package", strict + "/package", "external", "../embeddings/book.xlsx", ""},
		{"unrelated package URI", "ppt/charts/chart1.xml", "package", "https://example.com/package", "", "../embeddings/book.xlsx", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rels := []partRelationship{{ID: "rId1", Type: tc.actualType, TargetMode: tc.mode, Target: tc.target}}
			if got := relationshipPart(tc.part, "rId1", officeRels+"/"+tc.kind, rels); got != tc.want {
				t.Errorf("relationshipPart() = %q, want %q", got, tc.want)
			}
		})
	}
}
