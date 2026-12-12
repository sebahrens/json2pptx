package generator

import (
	"strings"
	"testing"
)

// An authored paragraph_space widens the space before each bullet group, so a
// short summary spaced to fill its placeholder is spaced (go-slide-creator-rb3e5).
func TestBulletGroupsHonourAuthoredParagraphSpace(t *testing.T) {
	build := func(opts ...autofitOption) string {
		shape := &shapeXML{TextBody: &textBodyXML{BodyProperties: &bodyPropertiesXML{}, Paragraphs: []paragraphXML{{}}}}
		content := BulletGroupsContent{Groups: []BulletGroup{
			{Header: "One", Bullets: []string{"support one"}},
			{Header: "Two", Bullets: []string{"support two"}},
			{Header: "Three", Bullets: []string{"support three"}},
		}}
		if err := setBulletGroupsParagraphs(shape, "body", content, -1, opts...); err != nil {
			t.Fatal(err)
		}
		var inner []string
		for _, p := range shape.TextBody.Paragraphs {
			if p.Properties != nil {
				inner = append(inner, p.Properties.Inner)
			}
		}
		return strings.Join(inner, "\n")
	}
	if got := build(); strings.Contains(got, `val="2000"`) {
		t.Fatalf("default spacing already carries 20pt: %s", got)
	}
	if got := build(withAuthoredParagraphSpace(2000)); strings.Count(got, `<a:spcBef><a:spcPts val="2000"/>`) != 2 {
		t.Fatalf("want 20pt before the second and third group: %s", got)
	}
}
